// Health-only probe for the score-only lesson-02–04 backend.
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

func main() {
	request, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:8080/health", nil)
	if err != nil {
		fmt.Println("probe=invalid_configuration")
		os.Exit(1)
	}
	client := &http.Client{
		Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Do(request)
	if err != nil {
		fmt.Println("probe=transport_failed")
		os.Exit(1)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		fmt.Printf("probe=http_failed status=%d\n", response.StatusCode)
		os.Exit(1)
	}
	if _, err := io.ReadAll(io.LimitReader(response.Body, 16<<10+1)); err != nil {
		fmt.Println("probe=body_failed")
		os.Exit(1)
	}
	fmt.Println("probe=ok operation=health")
}
