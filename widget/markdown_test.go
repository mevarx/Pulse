package widget

import (
	"strings"
	"testing"
	"time"

	"github.com/mevarx/Pulse/gfx"
)

// findText returns the cell coordinates of the first occurrence of needle in
// the (ASCII-prefix) plain-text rows of buf.
func findText(t *testing.T, buf *gfx.Buffer, needle string) (int, int) {
	t.Helper()
	for y, line := range strings.Split(buf.PlainText(), "\n") {
		if x := strings.Index(line, needle); x >= 0 {
			// Only valid while everything before x is single-width ASCII/box drawing.
			return gfx.StringWidth(line[:x]), y
		}
	}
	t.Fatalf("text %q not found in:\n%s", needle, buf.PlainText())
	return 0, 0
}

const mdSample = "# Title\n" +
	"\n" +
	"Hello **bold** and *it* and `code` here.\n" +
	"\n" +
	"- one\n" +
	"- two\n" +
	"  - nested\n" +
	"1. first\n" +
	"\n" +
	"> quote text\n" +
	"\n" +
	"---\n" +
	"\n" +
	"```go\n" +
	"func main() { fmt.Println(\"hi\") } // x\n" +
	"```\n"

func TestMarkdownBlocksAndInlineStyles(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	tok := ctx.Theme.Tokens
	buf := RenderMarkdown(ctx, mdSample, 40)
	plain := buf.PlainText()

	for _, want := range []string{"Title", "Hello bold and it and code here.", "• one", "• two", "  • nested", "1. first", "│ quote text", "func main()"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("rendered markdown missing %q:\n%s", want, plain)
		}
	}
	for _, bad := range []string{"# Title", "**", "`code`"} {
		if strings.Contains(plain, bad) {
			t.Fatalf("rendered markdown leaked raw syntax %q:\n%s", bad, plain)
		}
	}
	if !strings.Contains(plain, strings.Repeat("─", 40)) {
		t.Fatalf("horizontal rule missing:\n%s", plain)
	}

	// Heading: bold + Primary.
	if st := buf.At(0, 0).Style; st.Attrs&gfx.AttrBold == 0 || st.Fg != ctx.Color(tok.Primary) {
		t.Fatalf("heading style = %+v", st)
	}

	// Inline emphasis styles.
	x, y := findText(t, buf, "bold")
	if buf.At(x, y).Style.Attrs&gfx.AttrBold == 0 {
		t.Fatal("**bold** should be bold")
	}
	x, y = findText(t, buf, "it and")
	if buf.At(x, y).Style.Attrs&gfx.AttrItalic == 0 {
		t.Fatal("*it* should be italic")
	}
	x, y = findText(t, buf, "code here")
	cs := buf.At(x, y).Style
	if cs.Bg != ctx.Color(ctx.Theme.Overrides.InlineCodeBg) || cs.Fg != ctx.Color(ctx.Theme.Overrides.InlineCodeFg) {
		t.Fatalf("inline code style = %+v", cs)
	}
	// The space after the code span is not code-styled.
	if buf.At(x+4, y).Style.Bg == ctx.Color(ctx.Theme.Overrides.InlineCodeBg) {
		t.Fatal("space after inline code should not carry code background")
	}
}

func TestMarkdownCodeBlockHighlighting(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	tok := ctx.Theme.Tokens
	syn := ctx.Theme.Overrides.Syntax
	buf := RenderMarkdown(ctx, mdSample, 60)

	x, y := findText(t, buf, "func main()")
	if bg := buf.At(0, y).Style.Bg; bg != ctx.Color(tok.BgElevated) {
		t.Fatalf("code row bg = %+v, want BgElevated", bg)
	}
	if bg := buf.At(59, y).Style.Bg; bg != ctx.Color(tok.BgElevated) {
		t.Fatalf("code row should fill full width, edge bg = %+v", bg)
	}
	if fg := buf.At(x, y).Style.Fg; fg != ctx.Color(syn.Keyword) {
		t.Fatalf("keyword fg = %+v, want %+v", fg, ctx.Color(syn.Keyword))
	}
	if fg := buf.At(x+5, y).Style.Fg; fg != ctx.Color(syn.Function) {
		t.Fatalf("function-call fg = %+v, want %+v", fg, ctx.Color(syn.Function))
	}
	sx, _ := findText(t, buf, "\"hi\"")
	if fg := buf.At(sx, y).Style.Fg; fg != ctx.Color(syn.String) {
		t.Fatalf("string fg = %+v, want %+v", fg, ctx.Color(syn.String))
	}
	cx, _ := findText(t, buf, "// x")
	cell := buf.At(cx, y)
	if cell.Style.Fg != ctx.Color(syn.Comment) || cell.Style.Attrs&gfx.AttrItalic == 0 {
		t.Fatalf("comment style = %+v", cell.Style)
	}
	// Language label row sits above the code.
	if _, ly := findText(t, buf, "go"); ly >= y {
		t.Fatalf("language label row %d should precede code row %d", ly, y)
	}
}

func TestMarkdownHighlighterTokens(t *testing.T) {
	t.Parallel()

	kinds := func(lang, line string) map[string]hlKind {
		out := map[string]hlKind{}
		for _, tk := range newHighlighter(lang).line(line) {
			out[tk.text] = tk.kind
		}
		return out
	}

	g := kinds("go", `x := 42 // note`)
	if g["42"] != hlNumber || g["// note"] != hlComment {
		t.Fatalf("go tokens = %v", g)
	}

	j := kinds("json", `{"name": "pulse", "n": 3, "ok": true}`)
	if j[`"name"`] != hlFunction || j[`"pulse"`] != hlString || j["3"] != hlNumber || j["true"] != hlConstant {
		t.Fatalf("json tokens = %v", j)
	}

	b := kinds("bash", `if [ -n "$HOME" ]; then echo $HOME # hi`)
	if b["if"] != hlKeyword || b["$HOME"] != hlConstant || b["# hi"] != hlComment {
		t.Fatalf("bash tokens = %v", b)
	}

	// Block comments carry across lines.
	h := newHighlighter("c")
	if toks := h.line("int a; /* start"); toks[len(toks)-1].kind != hlComment || !h.inBlock {
		t.Fatalf("block comment start tokens = %v inBlock=%v", toks, h.inBlock)
	}
	if toks := h.line("end */ int b;"); toks[0].kind != hlComment || h.inBlock {
		t.Fatalf("block comment end tokens = %v inBlock=%v", toks, h.inBlock)
	}

	// Unknown languages stay plain.
	if toks := newHighlighter("brainfuck").line("+++[->+<]"); len(toks) != 1 || toks[0].kind != hlPlain {
		t.Fatalf("unknown lang tokens = %v", toks)
	}
}

func TestMarkdownWrappingAndEdgeCases(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)

	// Word wrap never exceeds the width and preserves every word.
	src := "the quick brown fox jumps over the lazy dog again and again"
	buf := RenderMarkdown(ctx, src, 16)
	lines := strings.Split(buf.PlainText(), "\n")
	if len(lines) < 4 {
		t.Fatalf("expected wrapped output, got %d lines:\n%s", len(lines), buf.PlainText())
	}
	for _, ln := range lines {
		if gfx.StringWidth(ln) > 16 {
			t.Fatalf("line %q exceeds width 16", ln)
		}
	}
	if strings.Join(strings.Fields(strings.Join(lines, " ")), " ") != src {
		t.Fatalf("wrapped words changed:\n%s", buf.PlainText())
	}

	// Hard wrap of an unbreakable token.
	hard := RenderMarkdown(ctx, "abcdefghijkl", 5)
	if got := hard.PlainText(); got != "abcde\nfghij\nkl" {
		t.Fatalf("hard wrap = %q", got)
	}

	// Unclosed markers stay literal.
	lit := RenderMarkdown(ctx, "**oops and *lone and `tick", 60)
	if got := lit.PlainText(); got != "**oops and *lone and `tick" {
		t.Fatalf("unclosed markers = %q", got)
	}

	// List continuation lines join the item and wrap with a hanging indent.
	list := RenderMarkdown(ctx, "- alpha beta gamma delta\n  epsilon", 14)
	ll := strings.Split(list.PlainText(), "\n")
	if ll[0] != "• alpha beta" || !strings.HasPrefix(ll[1], "  gamma") {
		t.Fatalf("list wrap:\n%s", list.PlainText())
	}

	// Empty source and tiny widths are safe.
	if b := RenderMarkdown(ctx, "", 10); b.Height != 1 || b.Width != 10 {
		t.Fatalf("empty render size = %dx%d", b.Width, b.Height)
	}
	if b := RenderMarkdown(ctx, "# h\n\n```\ncode\n```", 0); b.Width != 1 || b.Height < 1 {
		t.Fatalf("zero-width render size = %dx%d", b.Width, b.Height)
	}
	// CRLF sources render the same as LF.
	crlf := RenderMarkdown(ctx, "a\r\n\r\nb", 10).PlainText()
	if crlf != RenderMarkdown(ctx, "a\n\nb", 10).PlainText() {
		t.Fatalf("CRLF render differs: %q", crlf)
	}
}

func TestMarkdownComponentCaching(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	md := NewMarkdown("hello **world**")
	if md.Source() != "hello **world**" {
		t.Fatalf("Source() = %q", md.Source())
	}

	b1 := md.Buffer(ctx, 30)
	if md.Buffer(ctx, 30) != b1 {
		t.Fatal("Buffer should be cached for identical width/epoch")
	}
	if md.Buffer(ctx, 20) == b1 {
		t.Fatal("width change should re-render")
	}
	b2 := md.Buffer(ctx, 30)
	ctx.ThemeEpoch++
	if md.Buffer(ctx, 30) == b2 {
		t.Fatal("ThemeEpoch change should re-render")
	}
	if md.Height(ctx, 30) != 1 {
		t.Fatalf("Height = %d, want 1", md.Height(ctx, 30))
	}

	md.SetSource("# Changed")
	screen := gfx.NewBuffer(12, 2)
	md.Render(ctx, screen)
	if !strings.Contains(screen.PlainText(), "Changed") {
		t.Fatalf("Render after SetSource:\n%s", screen.PlainText())
	}

	// Rendering into a smaller buffer clips safely.
	small := gfx.NewBuffer(3, 1)
	NewMarkdown("abcdef\n\nghi").Render(ctx, small)
	if small.PlainText() != "abc" {
		t.Fatalf("clipped render = %q", small.PlainText())
	}
}
