package cmd

import "net/url"

func urlHost(u string) (string, error) {
	p, err := url.Parse(u)
	if err != nil {
		return "", err
	}
	return p.Hostname(), nil
}
