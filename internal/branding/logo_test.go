package branding

import "testing"

func TestValidateLogoRejectsNonImage(t *testing.T) {
	if _, err := validateLogo([]byte("not an image")); err == nil {
		t.Fatal("expected invalid image to be rejected")
	}
}

func TestValidateSVGRejectsActiveContent(t *testing.T) {
	cases := []string{
		`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><image href="https://example.com/a.png"/></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><style>@import url(https://example.com/x.css)</style></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><div>unsafe</div></foreignObject></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><animate attributeName="href" values="javascript:alert(1)"/></svg>`,
	}
	for _, input := range cases {
		if err := validateSVG([]byte(input)); err == nil {
			t.Errorf("expected unsafe SVG to be rejected: %s", input)
		}
	}
}

func TestValidateSVGAcceptsBasicVector(t *testing.T) {
	input := `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><path d="M1 1h98v38H1z" fill="#123456"/></svg>`
	if err := validateSVG([]byte(input)); err != nil {
		t.Fatalf("valid SVG rejected: %v", err)
	}
}
