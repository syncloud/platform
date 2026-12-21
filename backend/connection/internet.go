package connection

import (
	"fmt"
	"net/http"
	"time"
)

type InternetChecker interface {
	Check() error
}

type Internet struct {
	url      string
	client   *http.Client
	attempts int
	delay    time.Duration
}

func NewInternetChecker() InternetChecker {
	return &Internet{
		url:      "http://apps.syncloud.org/releases/stable/index",
		client:   &http.Client{Timeout: 10 * time.Second},
		attempts: 3,
		delay:    5 * time.Second,
	}
}

func (i *Internet) Check() error {
	var err error
	for attempt := 1; attempt <= i.attempts; attempt++ {
		err = i.check()
		if err == nil {
			return nil
		}
		if attempt < i.attempts {
			time.Sleep(i.delay)
		}
	}
	return err
}

func (i *Internet) check() error {
	response, err := i.client.Get(i.url)
	if err != nil {
		return fmt.Errorf("internet check url %s is not reachable, error: %s", i.url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("internet check, response status_code: %d", response.StatusCode)
	}
	return nil
}
