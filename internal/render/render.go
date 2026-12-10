package render

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Sayoner-000/agy-gomemory/internal/config"
	"github.com/Sayoner-000/agy-gomemory/internal/flow"
	"github.com/Sayoner-000/agy-gomemory/internal/mcp"
	"github.com/Sayoner-000/agy-gomemory/internal/theme"
)

const sideMargin = 4

func usableWidth(data InputData, opts Options) int {
	w := opts.Width
	if w <= 0 && data.TerminalWidth != nil && *data.TerminalWidth > 0 {
		w = *data.TerminalWidth
	}
	if w <= 0 {
		w = 80
	}
	w -= sideMargin
	if w < 20 {
		return 20
	}
	return w
}

func fmtCompact(n float64) string {
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return "0"
	}
	if n < 1000 {
		return fmt.Sprintf("%.0f", math.Round(n))
	}
	if n < 1_000_000 {
		return fmt.Sprintf("%.1fk", n/1000)
	}
	return fmt.Sprintf("%.2fM", n/1_000_000)
}

func extractCost(data InputData) (val float64, estimated bool, ok bool) {
	if len(data.Cost) > 0 {
		var f float64
		if json.Unmarshal(data.Cost, &f) == nil && !math.IsNaN(f) {
			return f, false, true
		}
		var obj struct {
			TotalUSD         *float64 `json:"total_usd"`
			TotalCostUSD     *float64 `json:"total_cost_usd"`
			EstimatedCostUSD *float64 `json:"estimated_cost_usd"`
			Total            *float64 `json:"total"`
			USD              *float64 `json:"usd"`
			Estimated        bool     `json:"estimated"`
		}
		if json.Unmarshal(data.Cost, &obj) == nil {
			for _, cand := range []*float64{obj.TotalUSD, obj.TotalCostUSD, obj.EstimatedCostUSD, obj.Total, obj.USD} {
				if cand != nil {
					return *cand, obj.Estimated, true
				}
			}
		}
	}
	if data.EstimatedCostUSD != nil {
		return *data.EstimatedCostUSD, true, true
	}
	return 0, false, false
}

func extractCacheHit(data InputData) (int, bool) {
	if data.ContextWindow == nil || data.ContextWindow.CurrentUsage == nil {
		return 0, false
	}
	u := data.ContextWindow.CurrentUsage
	var read, inp, create float64
	if u.CacheReadInputTokens != nil {
		read = *u.CacheReadInputTokens
	}
	if read <= 0 {
		return 0, false
	}
	if u.InputTokens != nil {
		inp = *u.InputTokens
	}
	if u.CacheCreationInputTokens != nil {
		create = *u.CacheCreationInputTokens
	}
	total := read + inp + create
	if total <= 0 {
		return 0, false
	}
	return int(math.Round((read / total) * 100)), true
}

func activeFamily(data InputData) string {
	var id string
	if data.Model != nil {
		id = data.Model.ID
		if id == "" {
			id = data.Model.DisplayName
		}
	}
	low := strings.ToLower(id)
	if strings.Contains(low, "gemini") || strings.Contains(low, "orchestrator") {
		return "gemini"
	}
	return "3p"
}

func isBucketActive(b *QuotaBucket) bool {
	return b != nil && !b.Disabled
}

func resetSeconds(b *QuotaBucket, now time.Time) (float64, bool) {
	if b == nil {
		return 0, false
	}
	if b.ResetInSeconds != nil {
		return *b.ResetInSeconds, true
	}
	if b.ResetTime != "" {
		if t, err := time.Parse(time.RFC3339, b.ResetTime); err == nil {
			return t.Sub(now).Seconds(), true
		}
	}
	return 0, false
}

// IsBurningFast indica si el consumo supera en >15 % el ritmo sostenible de la ventana.
func IsBurningFast(b *QuotaBucket, windowSecs float64, now time.Time) bool {
	if b == nil || b.RemainingFraction == nil {
		return false
	}
	frac := *b.RemainingFraction
	reset, ok := resetSeconds(b, now)
	if !ok || reset <= 0 || reset >= windowSecs || frac >= 1 {
		return false
	}
	return frac < (reset/windowSecs)-0.15
}

// FmtReset formatea segundos a "4h 25m", "6d 23h", "12m".
func FmtReset(seconds float64) string {
	if seconds <= 0 {
		return ""
	}
	s := int(seconds)
	d := s / 86400
	h := (s % 86400) / 3600
	m := (s % 3600) / 60
	if d > 0 {
		return fmt.Sprintf("%dd %dh", d, h)
	}
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	if m < 1 {
		m = 1
	}
	return fmt.Sprintf("%dm", m)
}

func pickQuota(data InputData) (label string, pct int, ok bool) {
	if data.Quota == nil {
		return "", 0, false
	}
	b := data.Quota[activeFamily(data)+"-5h"]
	if !isBucketActive(b) || b.RemainingFraction == nil {
		return "", 0, false
	}
	return "5h", int(math.Round(*b.RemainingFraction * 100)), true
}

// RenderMain dibuja la línea principal superior.
func RenderMain(data InputData, extras Extras, opts Options, hcdLine bool) string {
	p := NewPainter(opts.Palette, opts.Config.Style, opts.Color)
	width := usableWidth(data, opts)

	var size, inTok, outTok, pct float64
	var hasPct bool
	if data.ContextWindow != nil {
		if data.ContextWindow.ContextWindowSize != nil {
			size = *data.ContextWindow.ContextWindowSize
		}
		if data.ContextWindow.TotalInputTokens != nil {
			inTok = *data.ContextWindow.TotalInputTokens
		}
		if data.ContextWindow.TotalOutputTokens != nil {
			outTok = *data.ContextWindow.TotalOutputTokens
		}
		if data.ContextWindow.UsedPercentage != nil {
			pct = *data.ContextWindow.UsedPercentage
			hasPct = true
		}
	}
	if !hasPct && size > 0 {
		pct = (inTok / size) * 100
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	used := inTok
	if size > 0 {
		used = math.Round((size * pct) / 100)
	}

	barLen := 8
	if width > 100 {
		barLen = 12
	}

	barPct := pct
	barRole := "accent"
	if pct >= 80 {
		barRole = "error"
	} else if pct >= 50 || data.Exceeds200kTokens {
		barRole = "warning"
	}

	barLabelSuffix := ""
	if opts.Config.BarMode == config.BarQuota {
		if _, qPct, ok := pickQuota(data); ok {
			barPct = float64(qPct)
			barRole = "accent"
			if qPct < 20 {
				barRole = "error"
			} else if qPct < 50 {
				barRole = "warning"
			}
			barLabelSuffix = " 5h"
		}
	}

	brand := opts.Config.Brand
	if brand == "" {
		brand = "mem"
	}
	logo := p.Paint("accent", brand, true)
	if p.Enabled && p.Style != theme.StyleClean {
		logo = p.Chip("accent", "abismo", brand, true)
	}

	bar := p.Paint(barRole, fmt.Sprintf("[%s%s] %.0f%%%s",
		strings.Repeat("█", int(math.Round((barPct/100)*float64(barLen)))),
		strings.Repeat("░", barLen-int(math.Round((barPct/100)*float64(barLen)))),
		math.Round(barPct), barLabelSuffix), true)
	if p.Enabled && p.Style != theme.StyleClean {
		bar = fmt.Sprintf("%s %s", p.RenderBar(barPct, barLen, barRole, nil), p.Paint(barRole, fmt.Sprintf("%.0f%%%s", math.Round(barPct), barLabelSuffix), true))
	}

	ctxText := p.Paint("muted", fmt.Sprintf("(%s/%s)", fmtCompact(used), fmtCompact(size)), false)
	tokens := fmt.Sprintf("%s %s", p.Paint("muted", "↑"+fmtCompact(inTok), false), p.Paint("muted", "↓"+fmtCompact(outTok), false))

	cacheHit, hasCache := extractCacheHit(data)
	tokensWithCache := tokens
	if hasCache && opts.Config.ShowCache {
		tokensWithCache = fmt.Sprintf("%s %s %s", tokens, p.Paint("dim", "·", false), p.Paint("muted", fmt.Sprintf("caché %d%%", cacheHit), false))
	}

	costText := ""
	if opts.Config.ShowCost {
		cost, est, ok := extractCost(data)
		if ok && cost > 0 {
			prefix := ""
			if est {
				prefix = "~"
			}
			costText = p.Paint("warning", fmt.Sprintf("%s$%.3f", prefix, cost), false)
		} else {
			costText = p.Paint("muted", "$0.000", false)
		}
	}

	quotaText := ""
	if !opts.Config.Panel || opts.Config.BarMode == config.BarBoth {
		if qLabel, qPct, ok := pickQuota(data); ok {
			qRole := "cian"
			if qPct < 20 {
				qRole = "error"
			} else if qPct < 50 {
				qRole = "warning"
			}
			quotaText = p.Paint(qRole, fmt.Sprintf("%s %d%%", qLabel, qPct), false)
		}
	}

	model := "agy"
	if data.Model != nil {
		if data.Model.DisplayName != "" {
			model = data.Model.DisplayName
		} else if data.Model.ID != "" {
			model = data.Model.ID
		}
	}
	dirty := extras.Dirty || (data.VCS != nil && data.VCS.Dirty != nil && *data.VCS.Dirty)
	branchStyled := ""
	if extras.Branch != "" {
		star := ""
		if dirty {
			star = p.Paint("warning", "*", false)
		}
		branchStyled = p.Paint("muted", " ("+extras.Branch, false) + star + p.Paint("muted", ")", false)
	}

	modelPill := p.Paint("muted", model, false) + branchStyled
	modelOnly := p.Paint("muted", model, false)
	if p.Enabled && p.Style != theme.StyleClean {
		modelPill = p.Box("panel", p.Paint("text", model, false)+branchStyled)
		modelOnly = p.Chip("panel", "text", model, false)
	}

	hcdChip := ""
	if opts.Config.ShowHCD && extras.HCD != nil && extras.HCD.ID != "" && !hcdLine {
		txt := extras.HCD.ID
		isClarify := strings.EqualFold(extras.HCD.Stage, "clarify")
		if extras.HCD.Stage != "" {
			txt += " " + extras.HCD.Stage
		}
		if isClarify {
			txt += " ⚠"
		}
		if p.Enabled && p.Style != theme.StyleClean {
			if isClarify {
				hcdChip = p.Chip("warnBg", "warning", txt, true) + " "
			} else {
				hcdChip = p.Chip("lilaBg", "lila", txt, true) + " "
			}
		} else {
			if isClarify {
				hcdChip = p.Paint("warning", txt, true) + "  "
			} else {
				hcdChip = p.Paint("lila", txt, true) + "  "
			}
		}
	}

	sep := p.Paint("dim", "│", false)
	joinParts := func(parts ...string) string {
		var clean []string
		for _, s := range parts {
			if s != "" {
				clean = append(clean, s)
			}
		}
		return strings.Join(clean, " ")
	}
	withSep := func(s string) string {
		if s == "" {
			return ""
		}
		return sep + " " + s
	}

	var lefts []string
	if hasCache && opts.Config.ShowCache {
		lefts = append(lefts, joinParts(logo, bar, ctxText, sep, tokensWithCache, withSep(costText), withSep(quotaText)))
	}
	lefts = append(lefts,
		joinParts(logo, bar, ctxText, sep, tokens, withSep(costText), withSep(quotaText)),
		joinParts(logo, bar, ctxText, withSep(costText), withSep(quotaText)),
		joinParts(logo, bar, withSep(costText)),
		joinParts(logo, bar),
	)
	rights := []string{
		hcdChip + modelPill,
		hcdChip + modelOnly,
		strings.TrimSpace(hcdChip),
		"",
	}

	for _, right := range rights {
		for _, left := range lefts {
			gap := width - VisibleWidth(left) - VisibleWidth(right)
			if gap >= 1 {
				if right != "" {
					return left + strings.Repeat(" ", gap) + right
				}
				return left
			}
		}
	}
	return Truncate(lefts[len(lefts)-1], width)
}

type quotaGroup struct {
	key   string
	label string
}

var quotaGroups = []quotaGroup{
	{key: "gemini", label: "Gemini"},
	{key: "3p", label: "Claude/GPT"},
}

// RenderPanel dibuja el panel de cuota ancho (una línea por grupo).
func RenderPanel(data InputData, opts Options) []string {
	if data.Quota == nil {
		return nil
	}
	p := NewPainter(opts.Palette, opts.Config.Style, opts.Color)
	width := usableWidth(data, opts)
	active := activeFamily(data)
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}

	var groups []quotaGroup
	labelW := 0
	for _, g := range quotaGroups {
		if isBucketActive(data.Quota[g.key+"-5h"]) || isBucketActive(data.Quota[g.key+"-weekly"]) {
			groups = append(groups, g)
			if len(g.label) > labelW {
				labelW = len(g.label)
			}
		}
	}
	if len(groups) == 0 {
		return nil
	}

	cell := func(name string, b *QuotaBucket, barLen int, withReset bool, winSecs float64) string {
		if !isBucketActive(b) || b.RemainingFraction == nil {
			return p.Paint("muted", name+" —", false)
		}
		pct := math.Min(100, math.Max(0, *b.RemainingFraction*100))
		fast := IsBurningFast(b, winSecs, now)
		resetSec, hasReset := resetSeconds(b, now)
		var paceFrac *float64
		if hasReset && resetSec > 0 && resetSec < winSecs && pct < 100 {
			pf := resetSec / winSecs
			paceFrac = &pf
		}
		role := "accent"
		if pct < 20 {
			role = "error"
		} else if pct < 50 {
			role = "warning"
		}
		bar := ""
		if barLen > 0 {
			bar = p.RenderBar(pct, barLen, role, paceFrac) + " "
		}
		resetText := ""
		if withReset {
			rs := ""
			if hasReset {
				rs = FmtReset(resetSec)
			}
			rt := ""
			if rs != "" {
				rt = " · " + rs
			} else if pct >= 100 {
				rt = " · libre"
			}
			for len(rt) < 9 {
				rt += " "
			}
			paceMark := ""
			if fast {
				paceMark = p.Paint("warning", " ↓", false)
			}
			resetText = p.Paint("muted", rt, false) + paceMark
		}
		pctStr := fmt.Sprintf("%.1f%%", pct)
		if pct >= 100 {
			pctStr = fmt.Sprintf("%.0f%%", pct)
		}
		pctText := fmt.Sprintf("%5s", pctStr)
		return fmt.Sprintf("%s %s%s%s", p.Paint("muted", name, false), bar, p.Paint(role, pctText, true), resetText)
	}

	sep := p.Paint("dim", "│", false)
	var out []string
	for _, g := range groups {
		isAct := g.key == active
		marker := p.Paint("dim", "·", false)
		padded := fmt.Sprintf("%-*s", labelW, g.label)
		label := p.Paint("muted", padded, false)
		if isAct {
			marker = p.Paint("accent", "▶", true)
			label = p.Paint("text", padded, true)
		}
		fitted := ""
		for _, spec := range [][2]int{{16, 1}, {10, 1}, {10, 0}, {6, 0}, {0, 0}} {
			line := fmt.Sprintf("%s %s  %s  %s  %s",
				marker, label,
				cell("5h", data.Quota[g.key+"-5h"], spec[0], spec[1] == 1, 18_000),
				sep,
				cell("sem", data.Quota[g.key+"-weekly"], spec[0], spec[1] == 1, 604_800),
			)
			trimmed := strings.TrimRight(line, " ")
			if VisibleWidth(trimmed) <= width {
				fitted = trimmed
				break
			}
		}
		if fitted == "" {
			fitted = Truncate(fmt.Sprintf("%s %s %s", marker, label, cell("5h", data.Quota[g.key+"-5h"], 0, false, 18_000)), width)
		}
		out = append(out, fitted)
	}
	return out
}

// RenderPanelCompact dibuja el panel de cuota compacto para columna derecha.
func RenderPanelCompact(data InputData, opts Options, width int) []string {
	if data.Quota == nil {
		return nil
	}
	p := NewPainter(opts.Palette, opts.Config.Style, opts.Color)
	active := activeFamily(data)
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}

	var groups []quotaGroup
	labelW := 0
	for _, g := range quotaGroups {
		if isBucketActive(data.Quota[g.key+"-5h"]) || isBucketActive(data.Quota[g.key+"-weekly"]) {
			groups = append(groups, g)
			if len(g.label) > labelW {
				labelW = len(g.label)
			}
		}
	}
	if len(groups) == 0 {
		return nil
	}
	indent := strings.Repeat(" ", 2+labelW+2)

	cell := func(name string, b *QuotaBucket, barLen int, withReset bool, winSecs float64) string {
		tag := fmt.Sprintf("%-3s", name)
		if !isBucketActive(b) || b.RemainingFraction == nil {
			return p.Paint("muted", tag+" —", false)
		}
		pct := math.Min(100, math.Max(0, *b.RemainingFraction*100))
		fast := IsBurningFast(b, winSecs, now)
		resetSec, hasReset := resetSeconds(b, now)
		var paceFrac *float64
		if hasReset && resetSec > 0 && resetSec < winSecs && pct < 100 {
			pf := resetSec / winSecs
			paceFrac = &pf
		}
		role := "accent"
		if pct < 20 {
			role = "error"
		} else if pct < 50 {
			role = "warning"
		}
		bar := ""
		if barLen > 0 {
			bar = p.RenderBar(pct, barLen, role, paceFrac) + " "
		}
		resetText := ""
		if withReset {
			rs := ""
			if hasReset {
				rs = FmtReset(resetSec)
			}
			rt := ""
			if rs != "" {
				rt = " · " + rs
			} else if pct >= 100 {
				rt = " · libre"
			}
			paceMark := ""
			if fast {
				paceMark = p.Paint("warning", " ↓", false)
			}
			resetText = p.Paint("muted", rt, false) + paceMark
		}
		pctStr := fmt.Sprintf("%.1f%%", pct)
		if pct >= 100 {
			pctStr = fmt.Sprintf("%.0f%%", pct)
		}
		return fmt.Sprintf("%s %s%s%s", p.Paint("muted", tag, false), bar, p.Paint(role, fmt.Sprintf("%5s", pctStr), true), resetText)
	}

	fitRow := func(prefix, name string, b *QuotaBucket, winSecs float64) string {
		for _, spec := range [][2]int{{8, 1}, {6, 1}, {8, 0}, {4, 0}, {0, 0}} {
			line := prefix + cell(name, b, spec[0], spec[1] == 1, winSecs)
			if VisibleWidth(line) <= width {
				return line
			}
		}
		return Truncate(prefix+cell(name, b, 0, false, winSecs), width)
	}

	var lines []string
	for _, g := range groups {
		isAct := g.key == active
		marker := p.Paint("dim", "·", false)
		padded := fmt.Sprintf("%-*s", labelW, g.label)
		label := p.Paint("muted", padded, false)
		if isAct {
			marker = p.Paint("accent", "▶", true)
			label = p.Paint("text", padded, true)
		}
		head := fmt.Sprintf("%s %s  ", marker, label)
		has5h := isBucketActive(data.Quota[g.key+"-5h"])
		hasW := isBucketActive(data.Quota[g.key+"-weekly"])
		if has5h {
			lines = append(lines, fitRow(head, "5h", data.Quota[g.key+"-5h"], 18_000))
		}
		if hasW {
			pref := head
			if has5h {
				pref = indent
			}
			lines = append(lines, fitRow(pref, "sem", data.Quota[g.key+"-weekly"], 604_800))
		}
	}
	return lines
}

// RenderMCP dibuja los servidores MCP con ajuste progresivo y "+N" garantizado en overflow.
func RenderMCP(mcps []mcp.Server, opts Options, width, maxLines, labelW int) []string {
	if len(mcps) == 0 {
		return nil
	}
	if maxLines < 1 {
		maxLines = 1
	}
	if labelW < 5 {
		labelW = 5
	}
	p := NewPainter(opts.Palette, opts.Config.Style, opts.Color)
	useChips := p.Enabled && p.Style != theme.StyleClean
	prefix := p.Paint("muted", fmt.Sprintf("%-*s", labelW-2, "mcp"), false) + "  "
	indent := strings.Repeat(" ", labelW)
	sep := " " + p.Paint("dim", "·", false) + " "
	sepW := 3
	if useChips {
		sep = " "
		sepW = 1
	}

	formatItem := func(m mcp.Server, withCounts bool) string {
		if m.Status == "connected" {
			cnt := ""
			if withCounts && m.Tools > 0 {
				if useChips {
					cnt = " " + p.Paint("muted", fmt.Sprintf("%d", m.Tools), false)
				} else {
					cnt = " " + p.Paint("muted", fmt.Sprintf("(%d)", m.Tools), false)
				}
			}
			inner := p.Paint("accent", "●", false) + " " + p.Paint("text", m.Name, false) + cnt
			if useChips {
				return p.Box("panel", inner)
			}
			return inner
		}
		return p.Paint("muted", "○", false) + " " + p.Paint("muted", m.Name, false)
	}

	pack := func(withCounts bool, limit int) ([]string, bool) {
		items := make([]string, len(mcps))
		for i, m := range mcps {
			items[i] = formatItem(m, withCounts)
		}
		var lines []string
		var curItems []string
		curPrefix := prefix
		curW := labelW

		buildLine := func(pref string, parts []string) string {
			return pref + strings.Join(parts, sep)
		}

		for i, item := range items {
			itemW := VisibleWidth(item)
			need := itemW
			if len(curItems) > 0 {
				need += sepW
			}
			if curW+need <= width {
				curItems = append(curItems, item)
				curW += need
				continue
			}
			if len(lines)+1 < limit {
				if len(curItems) > 0 {
					lines = append(lines, buildLine(curPrefix, curItems))
				}
				curPrefix = indent
				curItems = []string{item}
				curW = labelW + itemW
				continue
			}
			// Última línea permitida: garantizar "+N" retrocediendo items si hace falta.
			rem := len(items) - i
			for {
				more := p.Paint("muted", fmt.Sprintf("+%d", rem), false)
				cand := buildLine(curPrefix, append(append([]string{}, curItems...), more))
				if VisibleWidth(cand) <= width || len(curItems) == 0 {
					lines = append(lines, Truncate(cand, width))
					return lines, true
				}
				curItems = curItems[:len(curItems)-1]
				rem++
			}
		}
		if len(curItems) > 0 {
			lines = append(lines, Truncate(buildLine(curPrefix, curItems), width))
		}
		return lines, false
	}

	if lines, ov := pack(true, 1); !ov {
		return lines
	}
	if lines, ov := pack(false, 1); !ov {
		return lines
	}
	if maxLines > 1 {
		if lines, ov := pack(true, maxLines); !ov {
			return lines
		}
		lines, _ := pack(false, maxLines)
		return lines
	}
	lines, _ := pack(false, 1)
	return lines
}

// RenderAgentMeta dibuja alertas vivas del agente y del loopBreaker.
func RenderAgentMeta(data InputData, turn *flow.Turn, opts Options, width int) []string {
	p := NewPainter(opts.Palette, opts.Config.Style, opts.Color)
	useChips := p.Enabled && p.Style != theme.StyleClean
	sep := " " + p.Paint("dim", "·", false) + " "
	var parts []string

	if data.ToolConfirmationPending {
		if useChips {
			parts = append(parts, p.Chip("warnBg", "warning", "⚠ esperando aprobación", true))
		} else {
			parts = append(parts, p.Paint("warning", "⚠ esperando aprobación", true))
		}
	} else if data.AgentState == "error" {
		if useChips {
			parts = append(parts, p.Chip("errBg", "error", "✗ error del agente", true))
		} else {
			parts = append(parts, p.Paint("error", "✗ error del agente", true))
		}
	}

	if opts.Config.LoopBreaker && turn != nil && turn.LoopWarning != "" {
		msg := "↻ bucle: " + turn.LoopWarning
		if useChips {
			parts = append(parts, p.Chip("warnBg", "warning", msg, true))
		} else {
			parts = append(parts, p.Paint("warning", msg, true))
		}
	}

	var runningSubs []SubagentInfo
	for _, s := range data.Subagents {
		if s.Status == "running" {
			runningSubs = append(runningSubs, s)
		}
	}
	if len(runningSubs) > 0 {
		var names []string
		for i := 0; i < len(runningSubs) && i < 2; i++ {
			n := runningSubs[i].Role
			if n == "" {
				n = runningSubs[i].Name
			}
			if n != "" {
				names = append(names, n)
			}
		}
		suffix := ""
		if len(names) > 0 {
			extra := ""
			if len(runningSubs) > 2 {
				extra = ", …"
			}
			suffix = " " + p.Paint("muted", "("+strings.Join(names, ", ")+extra+")", false)
		}
		noun := "subagentes"
		if len(runningSubs) == 1 {
			noun = "subagente"
		}
		parts = append(parts, fmt.Sprintf("%s %s%s", p.Paint("lila", "↳", false), p.Paint("text", fmt.Sprintf("%d %s", len(runningSubs), noun), false), suffix))
	}

	if data.TaskCount != nil && *data.TaskCount > 0 {
		noun := "tareas"
		if *data.TaskCount == 1 {
			noun = "tarea"
		}
		parts = append(parts, p.Paint("muted", fmt.Sprintf("%d %s", *data.TaskCount, noun), false))
	}

	if data.PendingInputCount != nil && *data.PendingInputCount > 0 {
		parts = append(parts, p.Paint("warning", fmt.Sprintf("%d en cola", *data.PendingInputCount), false))
	}

	if len(parts) == 0 {
		return nil
	}
	return []string{Truncate(strings.Join(parts, sep), width)}
}

// RenderSessionMeta dibuja modo, sandbox, vim y artefactos.
func RenderSessionMeta(data InputData, opts Options, width, labelW int) []string {
	if !opts.Config.ShowSessionMeta {
		return nil
	}
	p := NewPainter(opts.Palette, opts.Config.Style, opts.Color)
	useChips := p.Enabled && p.Style != theme.StyleClean
	sep := " " + p.Paint("dim", "·", false) + " "
	if useChips {
		sep = " "
	}
	var parts []string

	mode := strings.TrimSpace(data.CycleMode)
	if mode != "" {
		if useChips {
			switch mode {
			case "plan":
				parts = append(parts, p.Chip("lilaBg", "lila", mode, true))
			case "accept-edits":
				parts = append(parts, p.Chip("warnBg", "warning", mode, true))
			default:
				parts = append(parts, p.Chip("panel", "muted", mode, false))
			}
		} else {
			role := "muted"
			if mode == "plan" {
				role = "lila"
			} else if mode == "accept-edits" {
				role = "warning"
			}
			parts = append(parts, p.Paint(role, mode, mode == "plan"))
		}
	}

	if data.Sandbox != nil && data.Sandbox.Enabled {
		noNet := data.Sandbox.AllowNetwork != nil && !*data.Sandbox.AllowNetwork
		lbl := "sandbox"
		bg, fg := "panel", "cian"
		if noNet {
			lbl = "sandbox sin red"
			bg, fg = "warnBg", "warning"
		}
		if useChips {
			parts = append(parts, p.Chip(bg, fg, lbl, false))
		} else {
			parts = append(parts, p.Paint(fg, lbl, false))
		}
	}

	if data.Vim != nil && strings.TrimSpace(data.Vim.Mode) != "" {
		lbl := "vim " + strings.TrimSpace(data.Vim.Mode)
		if useChips {
			parts = append(parts, p.Chip("panel", "muted", lbl, false))
		} else {
			parts = append(parts, p.Paint("muted", lbl, false))
		}
	}

	if data.ArtifactCount != nil && *data.ArtifactCount > 0 {
		parts = append(parts, p.Paint("muted", fmt.Sprintf("%d art.", *data.ArtifactCount), false))
	}

	if len(parts) == 0 {
		return nil
	}
	if labelW < 6 {
		labelW = 6
	}
	prefix := p.Paint("muted", fmt.Sprintf("%-*s", labelW-2, "modo"), false) + "  "
	return []string{Truncate(prefix+strings.Join(parts, sep), width)}
}

// RenderHCD dibuja la línea de la unidad HCD con barra de progreso o badge de aclaración.
// syncHCDWithPlanSteps refleja el avance de `update_steps` de agy en la barra HCD
// mientras la unidad está en implementación y aún no tiene todas las tareas verificadas.
func syncHCDWithPlanSteps(hcd *HCDInfo, turn *flow.Turn) *HCDInfo {
	if hcd == nil || turn == nil || turn.PlanTotal <= 0 || hcd.Total <= 0 {
		return hcd
	}
	if !strings.EqualFold(hcd.Stage, "implement") && hcd.Done > 0 {
		return hcd
	}
	syncedDone := hcd.Done
	if turn.PlanTotal == hcd.Total {
		if turn.PlanDone > syncedDone {
			syncedDone = turn.PlanDone
		}
	} else if hcd.Done == 0 && turn.PlanDone > 0 {
		scaled := int(math.Round(float64(turn.PlanDone) / float64(turn.PlanTotal) * float64(hcd.Total)))
		if scaled > hcd.Total {
			scaled = hcd.Total
		}
		if scaled > syncedDone {
			syncedDone = scaled
		}
	}
	if syncedDone == hcd.Done {
		return hcd
	}
	copyHCD := *hcd
	copyHCD.Done = syncedDone
	return &copyHCD
}

func RenderHCD(hcd *HCDInfo, opts Options, width int) []string {
	if !opts.Config.ShowHCD || hcd == nil || hcd.ID == "" {
		return nil
	}
	isClarify := strings.EqualFold(hcd.Stage, "clarify")
	if hcd.Total <= 0 && !isClarify {
		return nil
	}
	p := NewPainter(opts.Palette, opts.Config.Style, opts.Color)
	useChips := p.Enabled && p.Style != theme.StyleClean
	sep := p.Paint("dim", "·", false)

	if isClarify && hcd.Total <= 0 {
		clarifyBadge := p.Paint("warning", "⚠ aclarar", true)
		if useChips {
			clarifyBadge = p.Chip("warnBg", "warning", "⚠ aclarar", true)
			badge := p.Box("lilaBg", p.Paint("violeta", "◆", false)+" "+p.Paint("lila", hcd.ID, true))
			kindStr := ""
			if hcd.Kind != "" {
				kindStr = " " + p.Paint("lila", hcd.Kind, false)
			}
			return []string{Truncate(fmt.Sprintf("%s%s  %s", badge, kindStr, clarifyBadge), width)}
		}
		head := p.Paint("lila", hcd.ID, true)
		if hcd.Kind != "" {
			head += " " + sep + " " + p.Paint("lila", hcd.Kind, false)
		}
		return []string{Truncate(fmt.Sprintf("%s %s  %s", p.Paint("violeta", "◆", false), head, clarifyBadge), width)}
	}
	ratio := math.Min(1, float64(hcd.Done)/float64(hcd.Total))
	const cells = 10
	filled := int(math.Round(ratio * cells))
	bar := p.Paint("accent", strings.Repeat("━", filled), false) + p.Paint("dim", strings.Repeat("─", cells-filled), false)
	nums := p.Paint("muted", fmt.Sprintf("%d/%d · %.0f %%", hcd.Done, hcd.Total, math.Round(ratio*100)), false)

	if useChips {
		badge := p.Box("lilaBg", p.Paint("violeta", "◆", false)+" "+p.Paint("lila", hcd.ID, true))
		var rest []string
		if hcd.Kind != "" {
			rest = append(rest, p.Paint("lila", hcd.Kind, false))
		}
		if hcd.Stage != "" {
			rest = append(rest, p.Paint("lila", hcd.Stage, false))
		}
		restStr := ""
		if len(rest) > 0 {
			restStr = " " + strings.Join(rest, " "+sep+" ")
		}
		return []string{Truncate(fmt.Sprintf("%s%s  %s  %s", badge, restStr, bar, nums), width)}
	}

	var head []string
	head = append(head, p.Paint("lila", hcd.ID, true))
	if hcd.Kind != "" {
		head = append(head, p.Paint("lila", hcd.Kind, false))
	}
	if hcd.Stage != "" {
		head = append(head, p.Paint("lila", hcd.Stage, false))
	}
	line := fmt.Sprintf("%s %s  %s  %s", p.Paint("violeta", "◆", false), strings.Join(head, " "+sep+" "), bar, nums)
	return []string{Truncate(line, width)}
}

func fmtDuration(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	if ms < 60_000 {
		return fmt.Sprintf("%.1fs", float64(ms)/1000.0)
	}
	m := ms / 60_000
	s := int(math.Round(float64(ms%60_000) / 1000.0))
	return fmt.Sprintf("%dm %ds", m, s)
}

// RenderFlow dibuja la lista de pasos del turno actual o reciente.
func RenderFlow(turn *flow.Turn, opts Options, width int) []string {
	if !opts.Config.Flow || turn == nil || len(turn.Steps) == 0 && turn.State == "idle" {
		return nil
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	nowMs := now.UnixMilli()
	if turn.FinishedAt != nil && nowMs-*turn.FinishedAt > flow.IdleVisible.Milliseconds() {
		return nil
	}
	p := NewPainter(opts.Palette, opts.Config.Style, opts.Color)
	sep := p.Paint("dim", "·", false)
	maxRecent := opts.Config.FlowSteps
	if maxRecent < 0 {
		maxRecent = 0
	}

	endMs := nowMs
	if turn.FinishedAt != nil {
		endMs = *turn.FinishedAt
	}
	turnMs := endMs - turn.TurnStartedAt
	errors := 0
	for _, s := range turn.Steps {
		if s.Status == "error" {
			errors++
		}
	}
	count := len(turn.Steps)
	stepWord := "pasos"
	if count == 1 {
		stepWord = "paso"
	}
	statParts := []string{
		p.Paint("muted", fmt.Sprintf("%d %s", count, stepWord), false),
		p.Paint("muted", fmtDuration(turnMs), false),
	}
	if errors > 0 {
		errWord := "fallos"
		if errors == 1 {
			errWord = "fallo"
		}
		statParts = append(statParts, p.Paint("error", fmt.Sprintf("%d %s", errors, errWord), false))
	}
	stats := strings.Join(statParts, " "+sep+" ")

	label := func(s flow.Step, bold bool) string {
		what := s.Summary
		if what == "" {
			what = s.Name
		}
		sub := ""
		if s.Sub {
			sub = p.Paint("lila", "↳ ", false)
		}
		det := ""
		if s.Detail != "" {
			det = "  " + p.Paint("muted", s.Detail, false)
		}
		return sub + p.Paint("text", what, bold) + det
	}

	var lines []string
	var running *flow.Step
	for i := len(turn.Steps) - 1; i >= 0; i-- {
		if turn.Steps[i].Status == "running" {
			running = &turn.Steps[i]
			break
		}
	}

	switch {
	case turn.State == "idle":
		if count == 0 {
			return nil
		}
		lines = append(lines, fmt.Sprintf("%s %s %s %s", p.Paint("accent", "✓", true), p.Paint("text", "turno terminado", false), sep, stats))
	case running != nil:
		lines = append(lines, fmt.Sprintf("%s %s  %s", p.Paint("accent", "●", true), label(*running, true), p.Paint("muted", fmtDuration(nowMs-running.StartedAt), false)))
	default:
		extra := ""
		if count > 0 {
			extra = " " + sep + " " + p.Paint("muted", fmt.Sprintf("tras %d %s", count, stepWord), false)
		}
		lines = append(lines, fmt.Sprintf("%s %s%s", p.Paint("accent", "●", true), p.Paint("text", "pensando", false), extra))
	}

	var nonRunning []flow.Step
	for i := range turn.Steps {
		if running != nil && &turn.Steps[i] == running {
			continue
		}
		nonRunning = append(nonRunning, turn.Steps[i])
	}
	startIdx := len(nonRunning) - maxRecent
	if startIdx < 0 {
		startIdx = 0
	}
	recent := nonRunning[startIdx:]
	for i := len(recent) - 1; i >= 0; i-- {
		s := recent[i]
		glyph, role := "✓", "muted"
		switch s.Status {
		case "running":
			glyph, role = "●", "accent"
		case "error":
			glyph, role = "✗", "error"
		case "stopped":
			glyph, role = "○", "muted"
		}
		dur := ""
		if s.DurationMs != nil {
			dur = "  " + p.Paint("muted", fmtDuration(*s.DurationMs), false)
		}
		lines = append(lines, fmt.Sprintf("  %s %s %s%s", p.Paint("dim", "├─", false), p.Paint(role, glyph, false), label(s, false), dur))
	}

	if turn.State != "idle" && count > 0 {
		runCount := 0
		if running != nil {
			runCount = 1
		}
		hidden := count - len(recent) - runCount
		more := ""
		if hidden > 0 {
			w := "anteriores"
			if hidden == 1 {
				w = "anterior"
			}
			more = " " + sep + " " + p.Paint("muted", fmt.Sprintf("%d %s", hidden, w), false)
		}
		lines = append(lines, fmt.Sprintf("  %s %s%s", p.Paint("dim", "└─", false), stats, more))
	} else if len(recent) > 0 && len(lines) > 0 {
		lines[len(lines)-1] = strings.Replace(lines[len(lines)-1], "├─", "└─", 1)
	}

	for i := range lines {
		lines[i] = Truncate(lines[i], width)
	}
	return lines
}

const rightDividerSentinel = "\x00RIGHT_DIVIDER\x00"

// ComposeLines ensambla todas las líneas de la barra (columns o stack).
func ComposeLines(data InputData, extras Extras, turn *flow.Turn, opts Options) []string {
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	width := usableWidth(data, opts)
	p := NewPainter(opts.Palette, opts.Config.Style, opts.Color)

	var mcps []mcp.Server
	if opts.Config.MCP {
		mcps = extras.MCPs
	}
	hasSessionMeta := opts.Config.ShowSessionMeta && (strings.TrimSpace(data.CycleMode) != "" ||
		(data.Sandbox != nil && data.Sandbox.Enabled) ||
		(data.Vim != nil && strings.TrimSpace(data.Vim.Mode) != "") ||
		(data.ArtifactCount != nil && *data.ArtifactCount > 0))
	hasRightContent := opts.Config.Panel || len(mcps) > 0 || hasSessionMeta
	useColumns := opts.Config.Layout != config.LayoutStack && hasRightContent && width >= 96

	var rightW, leftW int
	if useColumns {
		rightW = int(math.Floor(float64(width) * 0.38))
		if rightW < 36 {
			rightW = 36
		}
		if rightW > 46 {
			rightW = 46
		}
		leftW = width - rightW - 3
	} else {
		leftW = width
	}

	hcdView := syncHCDWithPlanSteps(extras.HCD, turn)
	hcdLines := RenderHCD(hcdView, opts, leftW)
	flowLines := RenderFlow(turn, opts, leftW)
	agentLines := RenderAgentMeta(data, turn, opts, leftW)
	leftBody := append(append(append([]string{}, hcdLines...), flowLines...), agentLines...)

	mainLine := RenderMain(data, extras, opts, len(hcdLines) > 0)
	lines := []string{mainLine}

	if useColumns && len(leftBody) > 0 {
		var rightParts [][]string
		if opts.Config.Panel {
			if q := RenderPanelCompact(data, opts, rightW); len(q) > 0 {
				rightParts = append(rightParts, q)
			}
		}
		labelW := 5
		if hasSessionMeta {
			labelW = 6
		}
		var metaLines []string
		if len(mcps) > 0 {
			metaLines = append(metaLines, RenderMCP(mcps, opts, rightW, 2, labelW)...)
		}
		if hasSessionMeta {
			metaLines = append(metaLines, RenderSessionMeta(data, opts, rightW, labelW)...)
		}
		if len(metaLines) > 0 {
			rightParts = append(rightParts, metaLines)
		}

		if len(rightParts) > 0 {
			var rightBody []string
			for i, part := range rightParts {
				if i > 0 {
					rightBody = append(rightBody, rightDividerSentinel)
				}
				rightBody = append(rightBody, part...)
			}
			lines = append(lines, p.Paint("dim", strings.Repeat("─", leftW+1)+"┬"+strings.Repeat("─", rightW+1), false))
			rows := len(leftBody)
			if len(rightBody) > rows {
				rows = len(rightBody)
			}
			for i := 0; i < rows; i++ {
				l := ""
				if i < len(leftBody) {
					l = leftBody[i]
				}
				r := ""
				if i < len(rightBody) {
					r = rightBody[i]
				}
				if r == rightDividerSentinel {
					lines = append(lines, fmt.Sprintf("%s %s", PadRight(l, leftW), p.Paint("dim", "├"+strings.Repeat("─", rightW+1), false)))
				} else {
					lines = append(lines, fmt.Sprintf("%s %s %s", PadRight(l, leftW), p.Paint("dim", "│", false), Truncate(r, rightW)))
				}
			}
			return lines
		}
	}

	var quotaLines []string
	if opts.Config.Panel {
		quotaLines = RenderPanel(data, opts)
	}
	labelW := 5
	if hasSessionMeta {
		labelW = 6
	}
	var mcpLines, sessLines []string
	if len(mcps) > 0 {
		mcpLines = RenderMCP(mcps, opts, width, 2, labelW)
	}
	if hasSessionMeta {
		sessLines = RenderSessionMeta(data, opts, width, labelW)
	}
	hasLeft := len(leftBody) > 0
	hasFooter := len(quotaLines) > 0 || len(mcpLines) > 0 || len(sessLines) > 0
	if !hasLeft && !hasFooter {
		return lines
	}

	rule := p.Paint("dim", strings.Repeat("─", width), false)
	lines = append(lines, rule)
	if hasLeft {
		lines = append(lines, leftBody...)
	}
	if hasLeft && hasFooter {
		lines = append(lines, rule)
	}
	lines = append(lines, quotaLines...)
	lines = append(lines, mcpLines...)
	lines = append(lines, sessLines...)
	return lines
}
