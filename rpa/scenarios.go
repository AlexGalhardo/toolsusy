package main

type scenario struct {
	name string
	run  func(*robot) error
}

// scenarios run in order on one window: each starts where the last one ended.
var scenarios = []scenario{
	{"first-run", func(r *robot) error {
		return steps(
			r.fillStep("Name", "Robot"),
			r.fillStep("Email", robotEmail),
			r.fillStep("Password", robotPassword),
			r.fillStep("Confirm password", robotPassword),
			r.captureStep("01-create-account"),
			r.pressStep("Create account"),
			r.seeStep("Search tools"),
			r.captureStep("02-home"),
		)
	}},
	{"theme", func(r *robot) error {
		return steps(r.pressStep("Light theme"), r.captureStep("03-home-light"), r.pressStep("Dark theme"))
	}},
	{"settings", func(r *robot) error {
		return steps(r.pressStep("Settings"), r.seeStep("CPU cores for parallel work"), r.captureStep("04-settings"))
	}},
	{"sign-in", func(r *robot) error {
		return steps(
			r.pressStep("Sign out"),
			r.fillStep("Email", robotEmail),
			r.fillStep("Password", "not the password"),
			r.pressStep("Sign in"),
			r.seeStep("Invalid email or password."),
			r.fillStep("Password", robotPassword),
			r.pressStep("Sign in"),
			r.seeStep("Search tools"),
		)
	}},
}

// steps runs each step until one fails.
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

func (r *robot) pressStep(label string) func() error { return func() error { return r.press(label) } }

func (r *robot) seeStep(label string) func() error { return func() error { return r.see(label) } }

func (r *robot) captureStep(name string) func() error { return func() error { return r.capture(name) } }

func (r *robot) see(label string) error {
	_, err := r.find("", label)

	return err
}
