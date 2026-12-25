package source

import "go/types"

// checker is a run of the check of Go, which panics on some code that it does not handle. It calls this program too, for each import and
// for each error.
type checker struct {
	config types.Config
	// isInOurs says that such a call has not returned.
	isInOurs bool
}

func checkerWith(config types.Config) *checker {
	c := &checker{config: config}
	if by := config.Importer; by != nil {
		c.config.Importer = importing(func(path string) (pkg *types.Package, err error) {
			c.inOurs(func() { pkg, err = by.Import(path) })
			return pkg, err
		})
	}
	if tell := config.Error; tell != nil {
		c.config.Error = func(err error) { c.inOurs(func() { tell(err) }) }
	}
	return c
}

type importing func(path string) (*types.Package, error)

func (i importing) Import(path string) (*types.Package, error) { return i(path) }

func (c *checker) inOurs(call func()) {
	c.isInOurs = true
	call()
	c.isInOurs = false
}

// ends runs a check and says whether it came to its end. Only a panic of the check itself is held here, and nothing that such a check
// told is to be used, as nobody says what of it is whole. A panic of this program is a mistake in it, and goes on.
func (c *checker) ends(check func(*types.Config)) (isEnded bool) {
	defer func() {
		if !c.isInOurs && recover() != nil {
			isEnded = false
		}
	}()
	check(&c.config)
	return true
}
