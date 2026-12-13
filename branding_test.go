package main

import "testing"

func TestBranding(t *testing.T) {
	if copyrightText != "© 2026 Label Babel · t.me/labelbabel" || copyrightURL != "https://t.me/labelbabel" {
		t.Fatal("incorrect copyright or link")
	}
	if footerStatusX+footerStatusW > footerBrandX || footerBrandX+footerBrandW > footerVersionX || footerVersionX+footerVersionW > 1280 {
		t.Fatal("overlapping footer columns")
	}
}
