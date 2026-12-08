package auth

import (
	"fmt"

	"github.com/go-ldap/ldap/v3"
)

type LdapClient struct {
	url string
}

func NewLdapClient() *LdapClient {
	return &LdapClient{url: "ldap://localhost:389"}
}

func (c *LdapClient) Connect() (*ldap.Conn, error) {
	conn, err := ldap.DialURL(c.url)
	if err != nil {
		return nil, fmt.Errorf("ldap connect: %w", err)
	}
	if err := conn.Bind(Domain, "syncloud"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("ldap root bind: %w", err)
	}
	return conn, nil
}

func (c *LdapClient) Disconnect(conn *ldap.Conn) {
	conn.Close()
}

func (c *LdapClient) Email(username string) (string, error) {
	conn, err := c.Connect()
	if err != nil {
		return "", err
	}
	defer c.Disconnect(conn)
	result, err := conn.Search(ldap.NewSearchRequest(
		fmt.Sprintf("ou=users,%s", Domain),
		ldap.ScopeSingleLevel, ldap.NeverDerefAliases, 1, 0, false,
		fmt.Sprintf("(cn=%s)", ldap.EscapeFilter(username)),
		[]string{"mail"}, nil,
	))
	if err != nil {
		return "", fmt.Errorf("ldap mail search: %w", err)
	}
	if len(result.Entries) == 0 {
		return "", fmt.Errorf("user not found: %s", username)
	}
	return result.Entries[0].GetAttributeValue("mail"), nil
}
