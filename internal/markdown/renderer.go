package markdown

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	htmlrenderer "github.com/yuin/goldmark/renderer/html"
)

type Renderer struct {
	engine goldmark.Markdown
	tpl    *template.Template
}

type DocumentOptions struct {
	Title      string
	Stylesheet string
}

type docData struct {
	Title        string
	DefaultCSS   string
	InlineCSS    template.CSS
	Stylesheet   string
	Body         template.HTML
	HasRemoteCSS bool
}

func New(unsafe bool) *Renderer {
	rendererOptions := []renderer.Option{}
	if unsafe {
		rendererOptions = append(rendererOptions, htmlrenderer.WithUnsafe())
	}

	engine := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(rendererOptions...),
	)

	return &Renderer{
		engine: engine,
		tpl:    template.Must(template.New("doc").Parse(documentTemplate)),
	}
}

func (r *Renderer) RenderFragment(src []byte) ([]byte, error) {
	var out bytes.Buffer
	if err := r.engine.Convert(src, &out); err != nil {
		return nil, fmt.Errorf("render markdown: %w", err)
	}
	return out.Bytes(), nil
}

func (r *Renderer) RenderDocument(src []byte, opts DocumentOptions) ([]byte, error) {
	fragment, err := r.RenderFragment(src)
	if err != nil {
		return nil, err
	}

	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = "Markdown Preview"
	}

	data := docData{
		Title:      title,
		DefaultCSS: defaultCSS,
		Body:       template.HTML(fragment),
	}

	css := strings.TrimSpace(opts.Stylesheet)
	if css != "" {
		if strings.HasPrefix(css, "http://") || strings.HasPrefix(css, "https://") {
			data.Stylesheet = css
			data.HasRemoteCSS = true
		} else {
			data.InlineCSS = template.CSS(css)
		}
	}

	var out bytes.Buffer
	if err := r.tpl.Execute(&out, data); err != nil {
		return nil, fmt.Errorf("render document template: %w", err)
	}

	return out.Bytes(), nil
}

const documentTemplate = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>{{.Title}}</title>
  <style>{{.DefaultCSS}}</style>
  {{if .InlineCSS}}<style>{{.InlineCSS}}</style>{{end}}
  {{if .HasRemoteCSS}}<link rel="stylesheet" href="{{.Stylesheet}}">{{end}}
</head>
<body>
  <main class="markdown-body">
{{.Body}}
  </main>
</body>
</html>
`

const defaultCSS = `:root {
  color-scheme: light;
  --bg: #f9fafb;
  --surface: #ffffff;
  --border: #d9dee7;
  --text: #0f172a;
  --muted: #334155;
  --accent: #0b57d0;
  --code-bg: #f1f5f9;
  --quote: #e2e8f0;
}
* { box-sizing: border-box; }
html, body { margin: 0; padding: 0; background: linear-gradient(180deg, #f8fbff, #f7f8fa); color: var(--text); }
body {
  font-family: "Iowan Old Style", "Palatino Linotype", Palatino, "URW Palladio L", serif;
  line-height: 1.65;
  text-rendering: optimizeLegibility;
}
.markdown-body {
  max-width: 920px;
  margin: 2rem auto;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 14px;
  padding: 2rem;
  box-shadow: 0 18px 60px rgba(15, 23, 42, 0.06);
}
h1, h2, h3, h4, h5, h6 {
  font-family: "Avenir Next", "Segoe UI", Helvetica, sans-serif;
  line-height: 1.25;
  margin-top: 1.6em;
  margin-bottom: 0.65em;
}
a { color: var(--accent); text-decoration-thickness: 1.5px; text-underline-offset: 2px; }
p, li, blockquote { color: var(--muted); }
pre, code {
  font-family: "Iosevka", "JetBrains Mono", Menlo, monospace;
}
pre {
  overflow-x: auto;
  background: var(--code-bg);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 0.85rem 1rem;
}
code {
  background: var(--code-bg);
  border: 1px solid var(--border);
  border-radius: 6px;
  padding: 0.1rem 0.35rem;
}
pre code {
  border: 0;
  padding: 0;
}
blockquote {
  margin: 1rem 0;
  padding: 0.3rem 1rem;
  border-left: 4px solid var(--quote);
}
img, video {
  max-width: 100%;
  height: auto;
}
table {
  width: 100%;
  border-collapse: collapse;
  border: 1px solid var(--border);
}
th, td {
  border: 1px solid var(--border);
  padding: 0.55rem 0.7rem;
}
@media (max-width: 820px) {
  .markdown-body {
    margin: 0;
    border-radius: 0;
    border-left: 0;
    border-right: 0;
    padding: 1.2rem;
  }
}
`
