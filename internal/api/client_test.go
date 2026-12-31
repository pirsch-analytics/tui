package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientLoginIgnoresCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			// the login must be sent from a first-party origin and without a client secret or old session
			_, err := r.Cookie(SessionCookieName)

			if r.Header.Get("Authorization") != "" || r.Header.Get("Origin") == "" || err == nil {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"errors":[{"code":"forbidden","message":"You don't have permission to perform this action."}]}`))
				return
			}

			http.SetCookie(w, &http.Cookie{Name: SessionCookieName, Value: "token"})
			_, _ = w.Write([]byte(`{"user_id":"user_1"}`))
		case "/api/v2/dashboards":
			cookie, err := r.Cookie(SessionCookieName)

			if err != nil || cookie.Value != "token" || r.Header.Get("Authorization") != "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}

			_, _ = w.Write([]byte(`[{"id":"dash_1","hostname":"example.com"}]`))
		}
	}))
	defer server.Close()

	for _, setup := range []func(*Client){
		func(c *Client) {},
		func(c *Client) { c.SetSecret("prsh_invalid") },
		func(c *Client) { c.SetSession("expired") },
	} {
		client, err := NewClient(ClientConfig{BaseURL: server.URL})

		if err != nil {
			t.Fatal(err)
		}

		setup(client)

		if _, err := client.Login(context.Background(), "user@example.com", "secret", false); err != nil {
			t.Fatalf("login failed: %v", err)
		}

		if client.SessionToken() != "token" || client.Secret() != "" {
			t.Fatal("session expected")
		}

		if dashboards, err := client.Dashboards(context.Background()); err != nil || len(dashboards) != 1 {
			t.Fatalf("dashboards expected: %v", err)
		}
	}
}

func TestClientClearCredentials(t *testing.T) {
	client, _ := NewClient(ClientConfig{})
	client.SetSecret("prsh_secret")
	clone := client.Clone()
	client.ClearCredentials()

	if client.Secret() != "" || clone.Secret() != "prsh_secret" {
		t.Fatal("credentials of the clone expected to be kept")
	}
}
