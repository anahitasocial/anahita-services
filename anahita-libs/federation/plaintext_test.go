package federation

import "testing"

func TestAMessageFromElsewhereIsPlainText(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`<p><span class="h-card"><a href="https://anahita.test/@amos" class="u-url mention">@<span>amos</span></a></span> Hello there<br>second line</p><p>Next &amp; last</p>`,
			"@amos Hello there\nsecond line\n\nNext & last"},
		{`<p>See <a href="https://social.example/x/1" rel="nofollow"><span class="invisible">https://</span><span class="ellipsis">social.example/x</span><span class="invisible">/1</span></a></p>`,
			"See https://social.example/x/1"},
		{`<p><a href="https://social.example/page">this page</a> <script>alert(1)</script></p>`,
			"this page (https://social.example/page)"},
	} {
		if got := PlainText(c.in); got != c.want {
			t.Errorf("PlainText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
