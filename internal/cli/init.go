package cli

import (
	"errors"
	"flag"

	"github.com/andrearaponi/walden-agentic-factory/internal/setup"
)

func init() {
	register(Command{
		Path: []string{"init"},
		Usage: "init <factory-dir> [--name <round>] [--prefix <prefix>] [--update-scripts] [--product <product-dir> [--as-it-is] [--with-open-rounds]] [--skill <dir>] | " +
			"init --new-product <product-dir> [--from <factory-dir> [--take <path>]...] | " +
			"init --take <path>... [--update] --from <factory-dir> --product <product-dir> | " +
			"init --update-product <product-dir>",
		Help:    "Create a round folder, manage a product factory folder, or adopt files from a round.",
		Roles:   []string{assistant},
		Example: `factory init ./my-round --name my-round --prefix r1`,
		Order:   435,
		Flags: func(fs *flag.FlagSet) {
			fs.String("name", "", "round name (default: folder base name)")
			fs.String("prefix", "", "agent name prefix (lowercase letters, digits, hyphens, at most 12 chars)")
			fs.String("from", "", "source round folder for --new-product or --take")
			fs.String("skill", "", "skill folder holding assets/factory (default: derived from binary path)")
			fs.Var(new(list), "product", "product factory folder")
			fs.Var(new(list), "new-product", "create a new product factory folder")
			fs.Var(new(list), "update-product", "three-way merge skill template updates into a product factory folder")
			fs.Var(new(list), "take", "relative file path in --from to adopt (repeatable)")
			fs.Bool("update-scripts", false, "refresh bin/ scripts and bin/factory without modifying templates")
			fs.Bool("as-it-is", false, "start a round on product files even when skill templates are newer or older")
			fs.Bool("with-open-rounds", false, "start a round even when .open-rounds lists another unclosed round")
			fs.Bool("update", false, "replace existing product files during --take")
		},
		Args: [2]int{0, 1},
		Run:  runInit,
	})
}

func runInit(c *Context) error {
	// Validate non-empty values for value-taking flags (except --prefix, which allows "").
	for _, flagName := range []string{"name", "from", "skill"} {
		if c.given(flagName) && c.option(flagName) == "" {
			return Wrong("--%s needs a non-empty value", flagName)
		}
	}
	products := c.repeated("product")
	newProducts := c.repeated("new-product")
	updateProducts := c.repeated("update-product")
	takes := c.repeated("take")
	for _, pair := range []struct {
		name string
		vals []string
	}{
		{"product", products},
		{"new-product", newProducts},
		{"update-product", updateProducts},
		{"take", takes},
	} {
		for _, v := range pair.vals {
			if v == "" {
				return Wrong("--%s needs a non-empty value", pair.name)
			}
		}
	}

	if len(products)+len(newProducts)+len(updateProducts) > 1 {
		return Wrong("give one of --product, --new-product and --update-product, with one folder")
	}

	dir := c.arg(0)
	from := c.option("from")
	takeUpdate := c.option("update") == "true"

	mode := setup.ModeRound
	product := ""
	switch {
	case len(newProducts) == 1:
		mode = setup.ModeNewProduct
		product = newProducts[0]
	case len(updateProducts) == 1:
		mode = setup.ModeUpdateProduct
		product = updateProducts[0]
	case len(takes) > 0:
		mode = setup.ModeTake
		if len(products) == 1 {
			product = products[0]
		}
	case len(products) == 1:
		product = products[0]
	}

	if mode == setup.ModeRound && dir == "" {
		return Wrong("missing <factory-dir>")
	}
	if mode == setup.ModeNewProduct && len(c.Args) > 0 {
		return Wrong("--new-product takes the folder of the product, and no other")
	}
	if mode == setup.ModeUpdateProduct && len(c.Args) > 0 {
		return Wrong("--update-product takes the folder of the product, and no other")
	}
	if from != "" && mode != setup.ModeNewProduct && mode != setup.ModeTake {
		return Wrong("--from goes with --new-product, or with --take and --product")
	}
	if len(takes) > 0 && from == "" {
		return Wrong("--take needs --from, the factory folder of the round that has the file")
	}
	if mode == setup.ModeTake && (product == "" || len(c.Args) > 0) {
		return Wrong("--take needs --product, the factory of the product that takes the file, and no other folder")
	}
	if takeUpdate && mode != setup.ModeTake {
		return Wrong("--update goes with --take, --from and --product")
	}

	name := c.option("name")
	if !setup.ValidRoundName(name) {
		return Wrong("the name of a round is one line, without a tab")
	}
	prefix := c.option("prefix")
	if !setup.ValidPrefix(prefix) {
		return Wrong("the prefix takes lowercase letters, digits and hyphens, starts with a letter, does not end with a hyphen, and is 12 characters at most")
	}

	opts := setup.Options{
		Mode:           mode,
		Dir:            dir,
		Name:           name,
		Prefix:         prefix,
		UpdateScripts:  c.option("update-scripts") == "true",
		Product:        product,
		AsItIs:         c.option("as-it-is") == "true",
		WithOpenRounds: c.option("with-open-rounds") == "true",
		From:           from,
		Take:           takes,
		TakeUpdate:     takeUpdate,
		Skill:          c.option("skill"),
		Stdout:         c.Env.Stdout,
		Stderr:         c.Env.Stderr,
		Executable:     c.Env.Exe,
		Now:            c.Env.Now,
		Zone:           c.Env.Zone,
	}
	err := setup.Run(opts)
	if err == nil {
		return nil
	}
	if errors.Is(err, setup.ErrUpdateIssues) {
		return exitStatus(1)
	}
	return Refuse("factory-init: %v", err)
}
