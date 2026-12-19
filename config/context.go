package config

// Context is the product-neutral identity of a server or account.
// Product auth fields stay in each tool.
type Context struct {
	ID       string
	Source   string
	ReadOnly bool
	Label    string
}
