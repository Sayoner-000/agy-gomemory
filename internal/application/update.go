package application

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/Sayoner-000/agy-gomemory/internal/application/ports"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/config"
	"github.com/Sayoner-000/agy-gomemory/internal/domain/update"
)

// UpdateInput define los parámetros CLI para `agy-gomemory update`.
type UpdateInput struct {
	Repo          string
	TargetVersion string
	CheckOnly     bool
	Force         bool
	IncludeFonts  bool
}

// UpdateUseCase consulta GitHub Releases, verifica SHA-256 y actualiza el binario atómicamente.
type UpdateUseCase struct {
	env     ports.EnvPort
	paths   ports.PathResolverPort
	client  ports.ReleaseClientPort
	cmdExec ports.CommandRunnerPort
}

// NewUpdateUseCase construye UpdateUseCase.
func NewUpdateUseCase(
	env ports.EnvPort,
	paths ports.PathResolverPort,
	client ports.ReleaseClientPort,
	cmdExec ports.CommandRunnerPort,
) *UpdateUseCase {
	return &UpdateUseCase{
		env:     env,
		paths:   paths,
		client:  client,
		cmdExec: cmdExec,
	}
}

// Execute realiza la comprobación o actualización completa y re-aplica la configuración tras actualizar.
func (u *UpdateUseCase) Execute(ctx context.Context, in UpdateInput, out, errOut io.Writer) error {
	p := u.paths.Resolve()
	repo := strings.TrimSpace(in.Repo)
	if repo == "" {
		repo = strings.TrimSpace(u.env.Getenv("AGY_GOMEMORY_REPO"))
	}
	targetVersion := strings.TrimSpace(in.TargetVersion)
	if targetVersion == "" {
		targetVersion = strings.TrimSpace(u.env.Getenv("AGY_GOMEMORY_VERSION"))
	}

	res, err := u.Run(ctx, update.Options{
		Repo:           repo,
		TargetVersion:  targetVersion,
		CurrentVersion: config.Version,
		BinaryPath:     p.Binary,
		CheckOnly:      in.CheckOnly,
		Force:          in.Force,
	}, out)
	if err != nil {
		return err
	}
	if !res.Updated {
		return nil
	}

	installArgs := []string{"install", "--yes", "--no-fonts"}
	if in.IncludeFonts {
		installArgs = []string{"install", "--yes", "--fonts"}
	}
	if err := u.cmdExec.RunCommand(ctx, p.Binary, installArgs, out, errOut); err != nil {
		return fmt.Errorf("el binario se actualizó a v%s, pero falló al re-aplicar la configuración: %w", res.TargetVersion, err)
	}
	return nil
}

// Run ejecuta el flujo de actualización y devuelve Result (también usable directamente en tests).
func (u *UpdateUseCase) Run(ctx context.Context, opts update.Options, out io.Writer) (update.Result, error) {
	if out == nil {
		out = io.Discard
	}
	repo := strings.TrimSpace(opts.Repo)
	if repo == "" {
		repo = update.DefaultRepo
	}
	if err := update.ValidateRepo(repo); err != nil {
		return update.Result{}, err
	}
	apiBase := strings.TrimSpace(opts.APIBaseURL)
	if apiBase == "" {
		apiBase = update.DefaultAPIBase
	}
	dlBase := strings.TrimSpace(opts.DownloadBaseURL)
	if dlBase == "" {
		dlBase = update.DefaultDownloadURL
	}
	goos := opts.GOOS
	if goos == "" {
		goos = u.client.GOOS()
	}
	goarch := opts.GOARCH
	if goarch == "" {
		goarch = u.client.GOARCH()
	}

	asset, err := update.AssetName(goos, goarch)
	if err != nil {
		return update.Result{}, err
	}

	currNorm := update.NormalizeVersion(opts.CurrentVersion)
	ua := "agy-gomemory/" + currNorm

	targetTag := strings.TrimSpace(opts.TargetVersion)
	if targetTag == "" || strings.EqualFold(targetTag, "latest") {
		targetTag, err = u.client.ResolveLatestTag(ctx, apiBase, repo, ua)
		if err != nil {
			return update.Result{}, err
		}
	} else if !strings.HasPrefix(targetTag, "v") {
		targetTag = "v" + targetTag
	}

	targetNorm := update.NormalizeVersion(targetTag)
	res := update.Result{
		PreviousVersion: currNorm,
		TargetVersion:   targetNorm,
		Asset:           asset,
		BinaryPath:      opts.BinaryPath,
		Available:       update.CompareVersions(currNorm, targetNorm) < 0 || (opts.TargetVersion != "" && !strings.EqualFold(opts.TargetVersion, "latest") && currNorm != targetNorm),
	}

	if !opts.Force && !res.Available {
		fmt.Fprintf(out, "✓ agy-gomemory ya está en la última versión (v%s).\n", currNorm)
		return res, nil
	}
	if opts.CheckOnly {
		fmt.Fprintf(out, "↑ Actualización disponible: v%s → v%s (%s)\n", currNorm, targetNorm, asset)
		fmt.Fprintln(out, "  Ejecuta `agy-gomemory update` para instalarla.")
		return res, nil
	}
	if strings.TrimSpace(opts.BinaryPath) == "" {
		return res, fmt.Errorf("ruta de binario destino vacía")
	}

	releaseBase := fmt.Sprintf("%s/%s/releases/download/%s", strings.TrimRight(dlBase, "/"), repo, targetTag)
	fmt.Fprintf(out, "Descargando agy-gomemory v%s (%s)...\n", targetNorm, asset)

	sumsBody, err := u.client.FetchChecksums(ctx, releaseBase+"/SHA256SUMS.txt", ua)
	if err != nil {
		return res, err
	}
	defer func() { _ = sumsBody.Close() }()

	expectedSum, err := update.ParseChecksumForAsset(io.LimitReader(sumsBody, update.MaxChecksumBytes), asset)
	if err != nil {
		return res, err
	}

	tmpPath, actualSum, err := u.client.DownloadToTemp(ctx, releaseBase+"/"+asset, opts.BinaryPath, ua, update.MaxBinaryBytes)
	if err != nil {
		return res, err
	}

	if actualSum != expectedSum {
		u.client.RemoveFile(tmpPath)
		return res, fmt.Errorf("checksum SHA-256 inválido para %s (esperado %s, recibido %s)", asset, expectedSum, actualSum)
	}

	if err := u.client.ReplaceBinaryAtomic(ctx, tmpPath, opts.BinaryPath, goos); err != nil {
		u.client.RemoveFile(tmpPath)
		return res, err
	}

	res.Updated = true
	fmt.Fprintf(out, "✓ Binario actualizado: v%s → v%s (SHA-256 verificado)\n", currNorm, targetNorm)
	return res, nil
}
