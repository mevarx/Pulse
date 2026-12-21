package widget

import (
	"strings"
	"unicode"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

// Markdown renders a lightweight Markdown subset (headings, paragraphs, inline
// bold/italic/code, bullet and numbered lists, blockquotes, horizontal rules,
// and fenced code blocks with keyword/string/comment/number highlighting) into
// a cached gfx.Buffer.
type Markdown struct {
	src string

	cached      *gfx.Buffer
	cachedW     int
	cachedEpoch uint64
	cachedNoCol bool
}

var _ pulse.Component = (*Markdown)(nil)

// NewMarkdown constructs a Markdown component for src.
func NewMarkdown(src string) *Markdown {
	return &Markdown{src: src}
}

// SetSource replaces the Markdown source and invalidates the render cache.
func (m *Markdown) SetSource(src string) {
	if src == m.src {
		return
	}
	m.src = src
	m.cached = nil
}

// Source returns the current Markdown source.
func (m *Markdown) Source() string { return m.src }

// Buffer returns the rendered buffer for width, cached until the source,
// width, ThemeEpoch, or color capability changes.
func (m *Markdown) Buffer(ctx pulse.FrameContext, width int) *gfx.Buffer {
	if width < 1 {
		width = 1
	}
	if m.cached != nil && m.cachedW == width && m.cachedEpoch == ctx.ThemeEpoch && m.cachedNoCol == ctx.Caps.NoColor {
		return m.cached
	}
	m.cached = RenderMarkdown(ctx, m.src, width)
	m.cachedW = width
	m.cachedEpoch = ctx.ThemeEpoch
	m.cachedNoCol = ctx.Caps.NoColor
	return m.cached
}

// Height returns the rendered height in rows at width.
func (m *Markdown) Height(ctx pulse.FrameContext, width int) int {
	return m.Buffer(ctx, width).Height
}

// Update implements pulse.Component (Markdown is non-interactive).
func (m *Markdown) Update(_ pulse.Msg, _ pulse.FrameContext) pulse.Cmd { return nil }

// Render copies the rendered Markdown (clipped to buf) into buf.
func (m *Markdown) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	src := m.Buffer(ctx, buf.Width)
	for y := 0; y < buf.Height && y < src.Height; y++ {
		copyRow(buf, y, src, y, 0)
	}
}

// ---------------------------------------------------------------------------
// Inline parsing

type mdFlags uint8

const (
	mdBold mdFlags = 1 << iota
	mdItalic
	mdCode
)

type mdSpan struct {
	text  string
	flags mdFlags
}

func indexRuneFrom(rs []rune, r rune, from int) int {
	for i := from; i < len(rs); i++ {
		if rs[i] == r {
			return i
		}
	}
	return -1
}

func indexSeqFrom(rs []rune, a, b rune, from int) int {
	for i := from; i+1 < len(rs); i++ {
		if rs[i] == a && rs[i+1] == b {
			return i
		}
	}
	return -1
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func parseInline(s string, flags mdFlags) []mdSpan {
	var spans []mdSpan
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			spans = append(spans, mdSpan{text: cur.String(), flags: flags})
			cur.Reset()
		}
	}

	rs := []rune(s)
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case r == '`':
			if j := indexRuneFrom(rs, '`', i+1); j > i+1 {
				flush()
				spans = append(spans, mdSpan{text: string(rs[i+1 : j]), flags: flags | mdCode})
				i = j + 1
				continue
			}
		case r == '*' && i+1 < len(rs) && rs[i+1] == '*':
			if j := indexSeqFrom(rs, '*', '*', i+2); j > i+2 {
				flush()
				spans = append(spans, parseInline(string(rs[i+2:j]), flags|mdBold)...)
				i = j + 2
				continue
			}
		case (r == '*' || r == '_') && i+1 < len(rs) && rs[i+1] != ' ' &&
			(r == '*' || i == 0 || !isWordRune(rs[i-1])):
			if j := indexRuneFrom(rs, r, i+1); j > i+1 && rs[j-1] != ' ' &&
				(r == '*' || j+1 >= len(rs) || !isWordRune(rs[j+1])) {
				flush()
				spans = append(spans, parseInline(string(rs[i+1:j]), flags|mdItalic)...)
				i = j + 1
				continue
			}
		}
		cur.WriteRune(r)
		i++
	}
	flush()
	return spans
}

type mdWord struct {
	text  string
	flags mdFlags
	space bool // preceded by whitespace
}

func spansToWords(spans []mdSpan) []mdWord {
	var out []mdWord
	pending := false
	for _, sp := range spans {
		parts := strings.Split(sp.text, " ")
		for j, p := range parts {
			if j > 0 {
				pending = true
			}
			if p == "" {
				continue
			}
			out = append(out, mdWord{text: p, flags: sp.flags, space: pending})
			pending = false
		}
	}
	return out
}

type mdPlaced struct {
	text  string
	flags mdFlags
	gap   bool
}

func wrapWords(words []mdWord, width int) [][]mdPlaced {
	if width < 1 {
		width = 1
	}
	var lines [][]mdPlaced
	var cur []mdPlaced
	curW := 0
	push := func() {
		lines = append(lines, cur)
		cur = nil
		curW = 0
	}

	for _, w := range words {
		ww := gfx.StringWidth(w.text)
		gap := w.space && curW > 0
		need := ww
		if gap {
			need++
		}
		if curW+need <= width {
			cur = append(cur, mdPlaced{text: w.text, flags: w.flags, gap: gap})
			curW += need
			continue
		}
		if curW > 0 {
			push()
		}
		if ww <= width {
			cur = append(cur, mdPlaced{text: w.text, flags: w.flags})
			curW = ww
			continue
		}
		// Hard-wrap a token wider than the line.
		var chunk strings.Builder
		cw := 0
		for _, r := range w.text {
			rw := gfx.RuneWidth(r)
			if cw+rw > width && cw > 0 {
				cur = append(cur, mdPlaced{text: chunk.String(), flags: w.flags})
				push()
				chunk.Reset()
				cw = 0
			}
			chunk.WriteRune(r)
			cw += rw
		}
		if chunk.Len() > 0 {
			cur = append(cur, mdPlaced{text: chunk.String(), flags: w.flags})
			curW = cw
		}
	}
	if len(cur) > 0 || len(lines) == 0 {
		lines = append(lines, cur)
	}
	return lines
}

// ---------------------------------------------------------------------------
// Renderer

type mdSeg struct {
	text string
	st   gfx.Style
}

type mdLine struct {
	segs    []mdSeg
	fill    gfx.Style
	hasFill bool
}

type mdRenderer struct {
	ctx   pulse.FrameContext
	width int
	lines []mdLine
	prev  string
}

func colorOr(c, fallback theme.Color) theme.Color {
	if c.Set {
		return c
	}
	return fallback
}

func segsWidth(segs []mdSeg) int {
	w := 0
	for _, s := range segs {
		w += gfx.StringWidth(s.text)
	}
	return w
}

func (r *mdRenderer) base() gfx.Style {
	tok := r.ctx.Theme.Tokens
	return r.ctx.Style(tok.FgBase, tok.BgBase)
}

func (r *mdRenderer) gap() {
	if len(r.lines) == 0 {
		return
	}
	last := r.lines[len(r.lines)-1]
	if len(last.segs) == 0 && !last.hasFill {
		return
	}
	r.lines = append(r.lines, mdLine{})
}

func (r *mdRenderer) wordStyle(flags mdFlags, base gfx.Style) gfx.Style {
	tok := r.ctx.Theme.Tokens
	ov := r.ctx.Theme.Overrides
	st := base
	if flags&mdCode != 0 {
		st = r.ctx.Style(colorOr(ov.InlineCodeFg, tok.Accent), colorOr(ov.InlineCodeBg, tok.BgElevated))
	}
	if flags&mdBold != 0 {
		st = st.Bold()
	}
	if flags&mdItalic != 0 {
		st = st.Italic()
	}
	return st
}

func (r *mdRenderer) emitWords(words []mdWord, first, rest []mdSeg, base gfx.Style) {
	avail := max(1, r.width-segsWidth(first))
	for li, ln := range wrapWords(words, avail) {
		var segs []mdSeg
		if li == 0 {
			segs = append(segs, first...)
		} else {
			segs = append(segs, rest...)
		}
		var prev mdFlags
		havePrev := false
		for _, p := range ln {
			if p.gap {
				st := base
				if havePrev && prev&mdCode != 0 && p.flags&mdCode != 0 {
					st = r.wordStyle(mdCode, base)
				}
				segs = append(segs, mdSeg{text: " ", st: st})
			}
			segs = append(segs, mdSeg{text: p.text, st: r.wordStyle(p.flags, base)})
			prev, havePrev = p.flags, true
		}
		r.lines = append(r.lines, mdLine{segs: segs})
	}
}

func isHorizontalRule(trim string) bool {
	compact := strings.ReplaceAll(trim, " ", "")
	if len(compact) < 3 {
		return false
	}
	c := compact[0]
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	for i := 0; i < len(compact); i++ {
		if compact[i] != c {
			return false
		}
	}
	return true
}

func parseHeading(trim string) (level int, text string, ok bool) {
	for level < len(trim) && trim[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level >= len(trim) || trim[level] != ' ' {
		return 0, "", false
	}
	text = strings.TrimSpace(trim[level:])
	text = strings.TrimSpace(strings.TrimRight(text, "#"))
	return level, text, true
}

func parseListMarker(line string) (indent int, marker, rest string, ok bool) {
	t := strings.TrimLeft(line, " \t")
	indent = len(line) - len(t)
	if len(t) >= 2 && (t[0] == '-' || t[0] == '*' || t[0] == '+') && t[1] == ' ' {
		return indent, "•", strings.TrimSpace(t[2:]), true
	}
	j := 0
	for j < len(t) && t[j] >= '0' && t[j] <= '9' {
		j++
	}
	if j > 0 && j <= 9 && j+1 < len(t) && (t[j] == '.' || t[j] == ')') && t[j+1] == ' ' {
		return indent, t[:j] + ".", strings.TrimSpace(t[j+2:]), true
	}
	return 0, "", "", false
}

func isFence(trim string) bool {
	return strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~")
}

func isBlockStart(line string) bool {
	trim := strings.TrimSpace(line)
	if trim == "" {
		return true
	}
	if isFence(trim) || strings.HasPrefix(trim, ">") || isHorizontalRule(trim) {
		return true
	}
	if _, _, ok := parseHeading(trim); ok {
		return true
	}
	_, _, _, isList := parseListMarker(line)
	return isList
}

func (r *mdRenderer) renderSource(src string) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	lines := strings.Split(src, "\n")
	tok := r.ctx.Theme.Tokens
	base := r.base()

	for i := 0; i < len(lines); {
		line := lines[i]
		trim := strings.TrimSpace(line)

		switch {
		case trim == "":
			r.prev = ""
			i++

		case isFence(trim):
			fence := trim[:3]
			lang := ""
			if fields := strings.Fields(trim[3:]); len(fields) > 0 {
				lang = strings.ToLower(fields[0])
			}
			i++
			var code []string
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence) {
				code = append(code, lines[i])
				i++
			}
			if i < len(lines) {
				i++ // closing fence
			}
			r.gap()
			r.codeBlock(lang, code)
			r.prev = "code"

		case isHorizontalRule(trim):
			r.gap()
			rule := strings.Repeat("─", max(1, r.width))
			r.lines = append(r.lines, mdLine{segs: []mdSeg{{text: rule, st: r.ctx.Style(tok.Border, tok.BgBase)}}})
			r.prev = "hr"
			i++

		default:
			if level, text, ok := parseHeading(trim); ok {
				r.gap()
				fg := tok.Primary
				switch level {
				case 1:
					fg = tok.Primary
				case 2:
					fg = tok.Accent
				default:
					fg = tok.Secondary
				}
				st := r.ctx.Style(fg, tok.BgBase).Bold()
				words := spansToWords(parseInline(text, 0))
				r.emitWords(words, nil, nil, st)
				r.prev = "heading"
				i++
				continue
			}

			if strings.HasPrefix(trim, ">") {
				var paras [][]string
				var curPara []string
				for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
					body := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">"))
					if body == "" {
						if len(curPara) > 0 {
							paras = append(paras, curPara)
							curPara = nil
						}
					} else {
						curPara = append(curPara, body)
					}
					i++
				}
				if len(curPara) > 0 {
					paras = append(paras, curPara)
				}
				r.gap()
				barSt := r.ctx.Style(tok.FgMuted, tok.BgBase)
				textSt := r.ctx.Style(tok.FgSubtle, tok.BgBase).Italic()
				prefix := []mdSeg{{text: "│ ", st: barSt}}
				for pi, para := range paras {
					if pi > 0 {
						r.lines = append(r.lines, mdLine{segs: []mdSeg{{text: "│", st: barSt}}})
					}
					words := spansToWords(parseInline(strings.Join(para, " "), 0))
					r.emitWords(words, prefix, prefix, textSt)
				}
				r.prev = "quote"
				continue
			}

			if indent, marker, rest, ok := parseListMarker(line); ok {
				j := i + 1
				for j < len(lines) && strings.TrimSpace(lines[j]) != "" && !isBlockStart(lines[j]) &&
					len(lines[j])-len(strings.TrimLeft(lines[j], " \t")) > indent {
					rest += " " + strings.TrimSpace(lines[j])
					j++
				}
				i = j
				if r.prev != "list" {
					r.gap()
				}
				level := indent / 2
				pad := strings.Repeat("  ", level)
				first := []mdSeg{
					{text: pad, st: base},
					{text: marker + " ", st: r.ctx.Style(tok.Accent, tok.BgBase)},
				}
				restPrefix := []mdSeg{{text: strings.Repeat(" ", segsWidth(first)), st: base}}
				r.emitWords(spansToWords(parseInline(rest, 0)), first, restPrefix, base)
				r.prev = "list"
				continue
			}

			// Paragraph: gather consecutive non-block lines.
			para := []string{trim}
			i++
			for i < len(lines) && !isBlockStart(lines[i]) {
				para = append(para, strings.TrimSpace(lines[i]))
				i++
			}
			r.gap()
			words := spansToWords(parseInline(strings.Join(para, " "), 0))
			r.emitWords(words, nil, nil, base)
			r.prev = "para"
		}
	}
}

// ---------------------------------------------------------------------------
// Fenced code blocks and syntax highlighting

func wrapSegs(segs []mdSeg, w int) [][]mdSeg {
	if w < 1 {
		w = 1
	}
	var rows [][]mdSeg
	var cur []mdSeg
	cw := 0
	for _, s := range segs {
		var b strings.Builder
		for _, r := range s.text {
			rw := gfx.RuneWidth(r)
			if rw == 0 {
				b.WriteRune(r)
				continue
			}
			if cw+rw > w && cw > 0 {
				if b.Len() > 0 {
					cur = append(cur, mdSeg{text: b.String(), st: s.st})
					b.Reset()
				}
				rows = append(rows, cur)
				cur = nil
				cw = 0
			}
			b.WriteRune(r)
			cw += rw
		}
		if b.Len() > 0 {
			cur = append(cur, mdSeg{text: b.String(), st: s.st})
		}
	}
	return append(rows, cur)
}

func (r *mdRenderer) hlStyle(k hlKind) gfx.Style {
	tok := r.ctx.Theme.Tokens
	syn := r.ctx.Theme.Overrides.Syntax
	bg := tok.BgElevated
	switch k {
	case hlKeyword:
		return r.ctx.Style(colorOr(syn.Keyword, tok.Primary), bg)
	case hlString:
		return r.ctx.Style(colorOr(syn.String, tok.Success), bg)
	case hlNumber:
		return r.ctx.Style(colorOr(syn.Number, tok.Warning), bg)
	case hlComment:
		return r.ctx.Style(colorOr(syn.Comment, tok.FgMuted), bg).Italic()
	case hlFunction:
		return r.ctx.Style(colorOr(syn.Function, tok.Info), bg)
	case hlType:
		return r.ctx.Style(colorOr(syn.Type, tok.Secondary), bg)
	case hlOperator:
		return r.ctx.Style(colorOr(syn.Operator, tok.FgSubtle), bg)
	case hlConstant:
		return r.ctx.Style(colorOr(syn.Constant, tok.Accent), bg)
	default:
		return r.ctx.Style(tok.FgBase, bg)
	}
}

func (r *mdRenderer) codeBlock(lang string, code []string) {
	tok := r.ctx.Theme.Tokens
	fill := r.ctx.Style(tok.FgBase, tok.BgElevated)

	if lang != "" {
		r.lines = append(r.lines, mdLine{
			segs:    []mdSeg{{text: " " + lang, st: r.ctx.Style(tok.FgMuted, tok.BgElevated).Dim()}},
			fill:    fill,
			hasFill: true,
		})
	}

	hl := newHighlighter(lang)
	avail := max(1, r.width-2)
	for _, raw := range code {
		raw = strings.ReplaceAll(raw, "\t", "    ")
		var segs []mdSeg
		for _, t := range hl.line(raw) {
			segs = append(segs, mdSeg{text: t.text, st: r.hlStyle(t.kind)})
		}
		for _, row := range wrapSegs(segs, avail) {
			full := append([]mdSeg{{text: " ", st: fill}}, row...)
			r.lines = append(r.lines, mdLine{segs: full, fill: fill, hasFill: true})
		}
	}
	if len(code) == 0 && lang == "" {
		r.lines = append(r.lines, mdLine{fill: fill, hasFill: true})
	}
}

type hlKind uint8

const (
	hlPlain hlKind = iota
	hlKeyword
	hlString
	hlNumber
	hlComment
	hlFunction
	hlType
	hlOperator
	hlConstant
)

type hlTok struct {
	text string
	kind hlKind
}

type highlighter struct {
	lang    string
	inBlock bool
}

const (
	goKeywords    = "break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var"
	goConstants   = "true false nil iota"
	goTypes       = "string int int8 int16 int32 int64 uint uint8 uint16 uint32 uint64 uintptr float32 float64 bool byte rune error any complex64 complex128"
	jsKeywords    = "async await break case catch class const continue debugger default delete do else export extends finally for function if import in instanceof let new of return static super switch this throw try typeof var void while with yield"
	jsConstants   = "true false null undefined NaN Infinity"
	tsKeywords    = jsKeywords + " interface type enum implements namespace declare readonly abstract as is keyof private protected public"
	pyKeywords    = "and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield"
	pyConstants   = "True False None"
	bashKeywords  = "if then else elif fi for while until do done case esac function in select time export local readonly return exit break continue source alias unset"
	rustKeywords  = "as async await break const continue crate dyn else enum extern fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait type unsafe use where while"
	rustConstants = "true false"
	cKeywords     = "auto break case char const continue default do double else enum extern float for goto if inline int long register return short signed sizeof static struct switch typedef union unsigned void volatile while class public private protected new delete namespace template this throw try catch final abstract interface extends implements import package"
	cConstants    = "true false NULL nullptr null"
	confConstants = "true false null yes no on off"
	jsonConstants = "true false null"
)

func canonicalLang(lang string) string {
	switch strings.ToLower(lang) {
	case "go", "golang":
		return "go"
	case "js", "javascript", "jsx", "mjs", "cjs":
		return "js"
	case "ts", "typescript", "tsx":
		return "ts"
	case "py", "python":
		return "python"
	case "sh", "bash", "zsh", "shell", "console":
		return "bash"
	case "json", "jsonc":
		return "json"
	case "rs", "rust":
		return "rust"
	case "c", "h", "cpp", "c++", "cc", "hpp", "java", "cs", "csharp", "kotlin", "swift":
		return "c"
	case "yaml", "yml", "toml", "ini":
		return "conf"
	default:
		return ""
	}
}

func newHighlighter(lang string) *highlighter {
	return &highlighter{lang: canonicalLang(lang)}
}

func inWordList(list, w string) bool {
	if w == "" {
		return false
	}
	from := 0
	for from < len(list) {
		i := strings.Index(list[from:], w)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(w)
		if (i == 0 || list[i-1] == ' ') && (end == len(list) || list[end] == ' ') {
			return true
		}
		from = i + 1
	}
	return false
}

func (h *highlighter) hasBlockComments() bool {
	switch h.lang {
	case "go", "js", "ts", "rust", "c":
		return true
	}
	return false
}

func (h *highlighter) lineCommentAt(rs []rune, i int) bool {
	switch h.lang {
	case "go", "js", "ts", "rust", "c":
		return rs[i] == '/' && i+1 < len(rs) && rs[i+1] == '/'
	case "python", "conf":
		return rs[i] == '#'
	case "bash":
		return rs[i] == '#' && (i == 0 || rs[i-1] == ' ' || rs[i-1] == '\t')
	}
	return false
}

func (h *highlighter) quoteIsString(r rune) bool {
	switch r {
	case '"':
		return true
	case '\'':
		return h.lang != "rust" && h.lang != "json"
	case '`':
		return h.lang == "go" || h.lang == "js" || h.lang == "ts"
	}
	return false
}

func scanString(rs []rune, i int, quote rune) int {
	j := i + 1
	for j < len(rs) {
		if rs[j] == '\\' && quote != '`' {
			j += 2
			continue
		}
		if rs[j] == quote {
			return j + 1
		}
		j++
	}
	return len(rs)
}

func isIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isIdentRune(r rune) bool  { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func (h *highlighter) classify(word string, call bool) hlKind {
	var kw, consts, types string
	switch h.lang {
	case "go":
		kw, consts, types = goKeywords, goConstants, goTypes
	case "js":
		kw, consts = jsKeywords, jsConstants
	case "ts":
		kw, consts = tsKeywords, jsConstants
	case "python":
		kw, consts = pyKeywords, pyConstants
	case "bash":
		kw = bashKeywords
	case "rust":
		kw, consts = rustKeywords, rustConstants
	case "c":
		kw, consts = cKeywords, cConstants
	case "conf":
		consts = confConstants
	case "json":
		consts = jsonConstants
	}
	switch {
	case inWordList(kw, word):
		return hlKeyword
	case inWordList(consts, word):
		return hlConstant
	case inWordList(types, word):
		return hlType
	case h.lang == "json":
		return hlPlain
	case call:
		return hlFunction
	case (h.lang == "go" || h.lang == "ts" || h.lang == "rust" || h.lang == "c") && unicode.IsUpper([]rune(word)[0]):
		return hlType
	}
	return hlPlain
}

func (h *highlighter) line(s string) []hlTok {
	if h.lang == "" {
		return []hlTok{{text: s, kind: hlPlain}}
	}
	rs := []rune(s)
	var out []hlTok
	add := func(k hlKind, from, to int) {
		if to <= from {
			return
		}
		text := string(rs[from:to])
		if k == hlPlain && len(out) > 0 && out[len(out)-1].kind == hlPlain {
			out[len(out)-1].text += text
			return
		}
		out = append(out, hlTok{text: text, kind: k})
	}

	i := 0
	for i < len(rs) {
		if h.inBlock {
			j := indexSeqFrom(rs, '*', '/', i)
			if j < 0 {
				add(hlComment, i, len(rs))
				return out
			}
			add(hlComment, i, j+2)
			i = j + 2
			h.inBlock = false
			continue
		}

		r := rs[i]
		if h.lineCommentAt(rs, i) {
			add(hlComment, i, len(rs))
			return out
		}
		if h.hasBlockComments() && r == '/' && i+1 < len(rs) && rs[i+1] == '*' {
			j := indexSeqFrom(rs, '*', '/', i+2)
			if j < 0 {
				h.inBlock = true
				add(hlComment, i, len(rs))
				return out
			}
			add(hlComment, i, j+2)
			i = j + 2
			continue
		}

		switch {
		case h.quoteIsString(r):
			j := scanString(rs, i, r)
			kind := hlString
			if h.lang == "json" {
				k := j
				for k < len(rs) && rs[k] == ' ' {
					k++
				}
				if k < len(rs) && rs[k] == ':' {
					kind = hlFunction
				}
			}
			add(kind, i, j)
			i = j

		case r == '$' && h.lang == "bash":
			j := i + 1
			if j < len(rs) && rs[j] == '{' {
				if e := indexRuneFrom(rs, '}', j); e >= 0 {
					j = e + 1
				}
			} else {
				for j < len(rs) && isIdentRune(rs[j]) {
					j++
				}
			}
			add(hlConstant, i, j)
			i = j

		case unicode.IsDigit(r) && (i == 0 || !isIdentRune(rs[i-1])):
			j := i + 1
			for j < len(rs) && (isIdentRune(rs[j]) || rs[j] == '.') {
				j++
			}
			add(hlNumber, i, j)
			i = j

		case isIdentStart(r):
			j := i + 1
			for j < len(rs) && isIdentRune(rs[j]) {
				j++
			}
			k := j
			for k < len(rs) && rs[k] == ' ' {
				k++
			}
			call := k < len(rs) && rs[k] == '('
			add(h.classify(string(rs[i:j]), call), i, j)
			i = j

		case strings.ContainsRune("+-*/%=<>!&|^~:?", r):
			j := i + 1
			for j < len(rs) && strings.ContainsRune("+-*/%=<>!&|^~:?", rs[j]) && !h.lineCommentAt(rs, j) {
				j++
			}
			add(hlOperator, i, j)
			i = j

		default:
			add(hlPlain, i, i+1)
			i++
		}
	}
	return out
}

// RenderMarkdown renders src into a new buffer of exactly width columns and
// as many rows as the content needs (at least 1). Headings, paragraphs, lists,
// blockquotes, rules, inline emphasis/code, and fenced code blocks are styled
// from ctx.Theme.
func RenderMarkdown(ctx pulse.FrameContext, src string, width int) *gfx.Buffer {
	if width < 1 {
		width = 1
	}
	r := &mdRenderer{ctx: ctx, width: width}
	r.renderSource(src)

	h := max(1, len(r.lines))
	buf := gfx.NewBuffer(width, h)
	buf.Clear(r.base())
	for y, ln := range r.lines {
		if ln.hasFill {
			buf.FillRect(0, y, width, 1, ' ', ln.fill)
		}
		x := 0
		for _, seg := range ln.segs {
			x += buf.WriteString(x, y, seg.text, seg.st)
		}
	}
	return buf
}
