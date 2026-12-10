package fonts

// FontInfo describe una fuente Nerd Font embebida en el binario.
type FontInfo struct {
	Family   string
	FileName string
	Asset    string
}

// InstallResult resume el resultado de instalar las Nerd Fonts embebidas.
type InstallResult struct {
	Dir            string
	Installed      []string
	AlreadyPresent []string
	CacheRefreshed bool
}

// Bundled devuelve el catálogo de Nerd Fonts embebidas en el binario instalador.
func Bundled() []FontInfo {
	return []FontInfo{
		{Family: "FiraCode Nerd Font", FileName: "FiraCodeNerdFont-Regular.ttf", Asset: "assets/FiraCodeNerdFont-Regular.ttf.gz"},
		{Family: "JetBrainsMono Nerd Font", FileName: "JetBrainsMonoNerdFont-Regular.ttf", Asset: "assets/JetBrainsMonoNerdFont-Regular.ttf.gz"},
		{Family: "MesloLGS Nerd Font", FileName: "MesloLGSNerdFont-Regular.ttf", Asset: "assets/MesloLGSNerdFont-Regular.ttf.gz"},
		{Family: "Symbols Nerd Font", FileName: "SymbolsNerdFont-Regular.ttf", Asset: "assets/SymbolsNerdFont-Regular.ttf.gz"},
	}
}
