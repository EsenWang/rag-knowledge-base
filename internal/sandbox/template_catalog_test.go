package sandbox

import "testing"

func TestIsStandardTemplateRecognizesProviderScopedName(t *testing.T) {
	for _, name := range []string{"domus", "team/domus", "project-b89e/Domus"} {
		if !isStandardTemplate(name) {
			t.Fatalf("expected %q to identify the Domus standard template", name)
		}
	}
	if isStandardTemplate("domus-custom") {
		t.Fatal("custom template must not be treated as the standard template")
	}
	if isStandardTemplate(DesktopTemplateName) {
		t.Fatal("the desktop sibling must not be classified as the CLI standard template")
	}
}

func TestIsDesktopTemplateRecognizesProviderScopedName(t *testing.T) {
	for _, name := range []string{"domus-desktop", "team/domus-desktop", "project-b89e/Domus-Desktop"} {
		if !isDesktopTemplate(name) {
			t.Fatalf("expected %q to identify the Domus desktop template", name)
		}
	}
	if isDesktopTemplate("domus") {
		t.Fatal("the CLI template must not be classified as desktop")
	}
	if isDesktopTemplate("domus-desktop-custom") {
		t.Fatal("a similarly prefixed custom name must not be the desktop template")
	}
}

func TestClassifyDomusTemplatePrefersNameOverImage(t *testing.T) {
	standard, desktop := classifyDomusTemplate(DesktopTemplateName, DefaultDockerImage)
	if standard || !desktop {
		t.Fatalf(
			"named desktop template must be desktop even if the image repo matches CLI, got standard=%v desktop=%v",
			standard, desktop,
		)
	}
	standard, desktop = classifyDomusTemplate(StandardTemplateName, DefaultDesktopDockerImage)
	if !standard || desktop {
		t.Fatalf(
			"named CLI template must stay CLI even if the image tag is desktop, got standard=%v desktop=%v",
			standard, desktop,
		)
	}
}

func TestClassifyDomusTemplateNamelessImageUsesTag(t *testing.T) {
	standard, desktop := classifyDomusTemplate("", DefaultDockerImage)
	if !standard || desktop {
		t.Fatalf("CLI image with no name must be standard, got standard=%v desktop=%v", standard, desktop)
	}
	standard, desktop = classifyDomusTemplate("", DefaultDesktopDockerImage)
	if standard || !desktop {
		t.Fatalf("desktop image with no name must be desktop, got standard=%v desktop=%v", standard, desktop)
	}
	standard, desktop = classifyDomusTemplate("", DefaultCubeDesktopTemplateImage)
	if standard || !desktop {
		t.Fatalf("Cube desktop image with no name must be desktop, got standard=%v desktop=%v", standard, desktop)
	}
}
