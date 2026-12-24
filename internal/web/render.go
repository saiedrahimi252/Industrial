package web

import (
	"bytes"
	"embed"
	"html/template"
	"net/http"
	"strings"
)

//go:embed templates/*.html
var templateFS embed.FS

var templates = template.Must(template.New("pages").Funcs(template.FuncMap{"slice": func(values ...any) []any { return values }}).ParseFS(templateFS, "templates/*.html"))

const pwaHead = `<link rel="manifest" href="/manifest.webmanifest">
<meta name="theme-color" content="#0f766e">
<meta name="mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-status-bar-style" content="default">
<style>
@media(max-width:700px){
  html{width:100%;overflow-x:hidden}
  body{max-width:100%;overflow-x:hidden}
  img,video,canvas,svg{max-width:100%;height:auto}
  input,select,textarea,button{max-width:100%;font-size:16px}
  table{max-width:100%}
  .table-wrap,.table-responsive{max-width:100%;overflow-x:auto;-webkit-overflow-scrolling:touch}
  .page,.page-content,.box,.container,.container-fluid{max-width:100%;box-sizing:border-box}
  .page,.page-content{padding-left:10px!important;padding-right:10px!important}
  button,a.btn,.btn{min-height:40px}
}
</style>`

const pwaBody = `<script>
if ('serviceWorker' in navigator && location.protocol === 'https:') {
  window.addEventListener('load', function () {
    navigator.serviceWorker.register('/service-worker.js').catch(function () {});
  });
}
</script>`

func Render(w http.ResponseWriter, name string, data any) {
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, name, data); err != nil {
		http.Error(w, "template render error", http.StatusInternalServerError)
		return
	}
	html := out.String()
	if strings.Contains(html, "</head>") {
		if !strings.Contains(html, `name="viewport"`) {
			html = strings.Replace(html, "</head>", `<meta name="viewport" content="width=device-width, initial-scale=1">`+pwaHead+"</head>", 1)
		} else {
			html = strings.Replace(html, "</head>", pwaHead+"</head>", 1)
		}
	}
	if strings.Contains(html, "</body>") {
		html = strings.Replace(html, "</body>", pwaBody+"</body>", 1)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(html))
}
