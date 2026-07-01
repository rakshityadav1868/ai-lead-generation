package browser


type Cookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain"`
	Path     string `json:"path"`
	Secure   bool   `json:"secure"`
	HTTPOnly bool   `json:"httpOnly"`
}

type Browser interface {
	Navigate(url string) error
	HTML() (string, error)
	Click(selector string) error
	Fill(selector, value string) error
	Cookies() ([]Cookie, error)
	SetCookies(cookies []Cookie) error
	Evaluate(expression string, result interface{}) error
	WaitVisible(selector string) error
	CurrentURL() (string, error)
	Screenshot() ([]byte, error)
	NewTab() (Browser, error)
	Close() error
}
