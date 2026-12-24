package generate

// Build tools size their worker pools from the host core count, which can be far above the
// CPU quota (and the memory) a constrained builder actually has. These values pin that
// parallelism to one job so concurrent compilers and installers do not exhaust memory.
// Values already set by a provider or railpack.json are left untouched.
var lowResourceVariables = map[string]string{
	// https://www.gnu.org/software/make/manual/html_node/Options_002fRecursion.html
	"MAKEFLAGS": "-j1",
	// https://doc.rust-lang.org/cargo/reference/environment-variables.html
	"CARGO_BUILD_JOBS": "1",
	// https://cmake.org/cmake/help/latest/envvar/CMAKE_BUILD_PARALLEL_LEVEL.html
	"CMAKE_BUILD_PARALLEL_LEVEL": "1",
	// `-p` is the go build parallelism flag; GOFLAGS is the documented way to set it for every go command
	// https://pkg.go.dev/cmd/go#hdr-Environment_variables
	"GOFLAGS": "-p=1",
	// uv defaults builds and installs to the visible core count, and downloads to 50
	// https://docs.astral.sh/uv/reference/environment/
	"UV_CONCURRENT_BUILDS":    "1",
	"UV_CONCURRENT_INSTALLS":  "1",
	"UV_CONCURRENT_DOWNLOADS": "4",
	// https://bundler.io/man/bundle-config.1.html
	"BUNDLE_JOBS": "1",
	// npm buffers every in-flight tarball, so fewer sockets lowers peak memory
	// https://docs.npmjs.com/cli/using-npm/config#maxsockets
	"NPM_CONFIG_MAXSOCKETS": "2",
	// install-php-extensions passes -j<nproc> to make, which overrides MAKEFLAGS and sees host cores
	// https://github.com/mlocati/docker-php-extension-installer
	"IPE_PROCESSOR_COUNT": "1",
	// https://getcomposer.org/doc/03-cli.md#composer-max-parallel-http
	"COMPOSER_MAX_PARALLEL_HTTP": "4",
}

// applyLowResourceProfile caps build parallelism when RAILPACK_LOW_RESOURCE is set. It is opt-in
// because it slows builds on hosts that have the cores and memory to spare.
func (c *GenerateContext) applyLowResourceProfile() {
	if c.Env == nil || !c.Env.IsConfigVariableTruthy("LOW_RESOURCE") {
		return
	}

	for _, step := range c.Steps {
		switch s := step.(type) {
		case *CommandStepBuilder:
			for name, value := range lowResourceVariables {
				if _, set := s.Variables[name]; !set {
					s.Variables[name] = value
				}
			}
		case *MiseStepBuilder:
			// mise installs up to 8 tools at once by default, each download and extraction in parallel
			// https://mise.jdx.dev/configuration/settings.html#jobs
			if _, set := s.MiseSettings["jobs"]; !set {
				s.AddMiseSetting("jobs", 1)
			}
			// runtimes such as Ruby and Erlang may compile from source during mise install
			if _, set := s.Variables["MAKEFLAGS"]; !set {
				s.Variables["MAKEFLAGS"] = lowResourceVariables["MAKEFLAGS"]
			}
		}
	}
}
