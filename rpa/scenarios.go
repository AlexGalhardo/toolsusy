package main

import "path/filepath"

type scenario struct {
	name string
	run  func(*robot) error
}

// scenarios run in order on one live native window: each starts where the
// previous scenario ended, exercising 100% of routes, forms, inputs, buttons,
// shortcuts, and feature workflows.
var scenarios = []scenario{
	{"auth-signup", runAuthSignup},
	{"shell-and-home", runShellAndHome},
	{"settings-and-2fa", runSettingsAnd2FA},
	{"secondary-screens", runSecondaryScreens},
	{"api-client-full", runAPIClientFull},
	{"images-all", runImagesAll},
	{"archives-all", runArchivesAll},
	{"pdf-qpdf-all", runPDFQPDFAll},
	{"pdf-optional-engines-all", runPDFOptionalEnginesAll},
	{"suite-productivity-network", runSuiteProductivityNetwork},
	{"dev-data-and-schema", runDevDataAndSchema},
	{"dev-text-and-secrets", runDevTextAndSecrets},
	{"brazil-all", runBrazilAll},
	{"llm-all", runLLMAll},
	{"history-and-light-theme", runHistoryAndLightTheme},
}

func steps(all ...func() error) error {
	for _, step := range all {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

func (r *robot) fillStep(label, text string) func() error {
	return func() error { return r.fill(label, text) }
}

func (r *robot) writeStep(label, text string) func() error {
	return func() error { return r.write(label, text) }
}

func (r *robot) pressStep(label string) func() error {
	return func() error { return r.press(label) }
}

func (r *robot) pressAnyStep(label string) func() error {
	return func() error { return r.pressAny(label) }
}

func (r *robot) pressRoleStep(role, label string) func() error {
	return func() error { return r.pressRole(role, label) }
}

func (r *robot) pressNthStep(role, label string, idx int) func() error {
	return func() error { return r.pressNth(role, label, idx) }
}

func (r *robot) selectStep(selectLabel, optionLabel string) func() error {
	return func() error { return r.selectOption(selectLabel, optionLabel) }
}

func (r *robot) incStep(label string) func() error {
	return func() error { return r.increment(label) }
}

func (r *robot) decStep(label string) func() error {
	return func() error { return r.decrement(label) }
}

func (r *robot) keyStep(key string) func() error {
	return func() error { return r.sendKey(key) }
}

func (r *robot) seeStep(label string) func() error {
	return func() error { return r.see(label) }
}

func (r *robot) seeContainsStep(substr string) func() error {
	return func() error { return r.seeContains(substr) }
}

func (r *robot) absentStep(label string) func() error {
	return func() error { return r.absent(label) }
}

func (r *robot) disabledStep(label string, want bool) func() error {
	return func() error { return r.assertDisabled("button", label, want) }
}

func (r *robot) captureStep(name string) func() error {
	return func() error { return r.capture(name) }
}

// addStep adds one of the seed files to the generic tool screen.
func (r *robot) addStep(name string) func() error {
	return func() error {
		return steps(
			r.fillStep("File path", filepath.Join(r.dir, name)),
			r.pressStep("Add path"),
		)
	}
}
