package pdfstyle

import (
	"strings"
	"testing"
)

func TestSanitizeRichHTML(t *testing.T) {
	for _, attack := range []string{
		`<img src=x/onerror=alert(document.domain)>`,
		`<p>Hallo<script>alert(1)</script></p>`,
		`<a href="javascript:alert(1)">x</a>`,
		`<svg><animate onbegin=alert(1)></svg>`,
		`<p style="background:url(javascript:alert(1))" onclick="x()">t</p>`,
		`<iframe srcdoc="<script>alert(1)</script>"></iframe>`,
		`<math><mtext><table><mglyph><style><img src=x onerror=alert(1)>`,
	} {
		out := strings.ToLower(SanitizeRichHTML(attack))
		for _, bad := range []string{"<script", "onerror", "onclick", "onbegin", "javascript:", "<img", "<iframe", "<svg", "<a ", "url("} {
			if strings.Contains(out, bad) {
				t.Errorf("%q survived in %q", bad, out)
			}
		}
	}
	keep := `<p style="text-align: center; color: #112233"><b>Fett</b> <i>kursiv</i> <u>u</u> <s>s</s></p><ul><li>eins</li></ul><hr data-page-break="true"><font color="#aa0000">rot</font>`
	out := SanitizeRichHTML(keep)
	for _, want := range []string{"text-align: center", "color: #112233", "<b>Fett</b>", "<li>eins</li>", `data-page-break="true"`, `color="#aa0000"`} {
		if !strings.Contains(out, want) {
			t.Errorf("formatting %q lost: %s", want, out)
		}
	}
	if got := SanitizeRichHTML("Preis: 5 € & mehr"); got != "Preis: 5 € & mehr" {
		t.Errorf("plain text must stay unchanged: %q", got)
	}
}
