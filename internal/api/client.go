package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"bytes"
	"time"
)

type Client struct {
	BaseURL  string
	User     string
	Password string
	http     *http.Client
}

func NewClient(baseURL, user, password string) *Client {
	return &Client{
		BaseURL:  baseURL,
		User:     user,
		Password: password,
		http:     &http.Client{Timeout: 10 * time.Second},
	}
}

type Worker struct {
	ID          string   `json:"id"`
	LastSeen    string   `json:"lastSeen"`
	OnlineHours float64  `json:"onlineHours"`
	Online      bool     `json:"online"`
	Pick        []string `json:"pick"`
}

type Pipeline struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Icon        string   `json:"icon"`
	SourceTypes []string `json:"sourceTypes"`
	JobType     string   `json:"jobType"`
	DesignedBy  string   `json:"designedBy"`
}

type Job struct {
	JobID      string `json:"jobId"`
	Pipeline   string `json:"pipeline"`
	Status     string `json:"status"`
	Stage      string `json:"stage"`
	Progress   int    `json:"progress"`
	WorkerID   string `json:"workerId"`
	UserID     string `json:"userId"`
	CreatedAt  string `json:"createdAt"`
	Error      string `json:"error"`
}

type AppToken struct {
	Token      string `json:"token"`
	Label      string `json:"label"`
	Expiration string `json:"expiration_date"`
	Created    string `json:"created_date"`
}

type Matrix map[string]map[string]int

// Store API types (optional, XIS-only — 404 on OpenCloud)
type StoreInfo struct {
	Type   string `json:"type"`
	DSN    string `json:"dsn,omitempty"`
	Status string `json:"status"`
}

type StoreJob struct {
	JID       int64  `json:"jid"`
	ServiceID int    `json:"serviceId"`
	Parameter string `json:"parameter"`
	State     int    `json:"state"`
	Priority  int    `json:"priority"`
	Result    string `json:"result,omitempty"`
	StartTime string `json:"startTime,omitempty"`
}

type StoreService struct {
	ServiceID   int    `json:"serviceId"`
	Description string `json:"description"`
	BasePrio    int    `json:"basePrio"`
}

func (c *Client) do(method, path string, body interface{}) ([]byte, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.BaseURL+path, r)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.User, c.Password)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(data))
	}
	return data, nil
}

func (c *Client) GetWorkers() ([]Worker, error) {
	data, err := c.do("GET", "/api/v0/jobs/workers", nil)
	if err != nil {
		return nil, err
	}
	var resp struct{ Workers []Worker `json:"workers"` }
	return resp.Workers, json.Unmarshal(data, &resp)
}

func (c *Client) GetPipelines() ([]Pipeline, error) {
	data, err := c.do("GET", "/api/v0/jobs/pipelines", nil)
	if err != nil {
		return nil, err
	}
	var resp struct{ Pipelines []Pipeline `json:"pipelines"` }
	return resp.Pipelines, json.Unmarshal(data, &resp)
}

func (c *Client) GetMatrix() (Matrix, error) {
	data, err := c.do("GET", "/api/v0/jobs/matrix", nil)
	if err != nil {
		return nil, err
	}
	var resp struct{ Workers Matrix `json:"workers"` }
	return resp.Workers, json.Unmarshal(data, &resp)
}

func (c *Client) SetMatrix(m Matrix) error {
	_, err := c.do("PUT", "/api/v0/jobs/matrix", map[string]interface{}{"workers": m})
	return err
}

func (c *Client) DeleteWorker(id string) error {
	_, err := c.do("DELETE", "/api/v0/jobs/matrix/workers/"+id, nil)
	return err
}

// GetMetrics fetches /metrics (Prometheus text format) and parses key values.
func (c *Client) GetMetrics() (map[string]int64, error) {
	data, err := c.do("GET", "/metrics", nil)
	if err != nil {
		return nil, err
	}
	result := make(map[string]int64)
	for _, line := range bytes.Split(data, []byte("\n")) {
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		parts := bytes.Fields(line)
		if len(parts) == 2 {
			var v int64
			fmt.Sscanf(string(parts[1]), "%d", &v)
			result[string(parts[0])] = v
		}
	}
	return result, nil
}

func (c *Client) GetTokens() ([]AppToken, error) {
	data, err := c.do("GET", "/auth-app/tokens", nil)
	if err != nil {
		return nil, err
	}
	var tokens []AppToken
	return tokens, json.Unmarshal(data, &tokens)
}

func (c *Client) CreateToken(label, expiry string) (*AppToken, error) {
	data, err := c.do("POST", "/auth-app/tokens?label="+label+"&expiry="+expiry, nil)
	if err != nil {
		return nil, err
	}
	var token AppToken
	return &token, json.Unmarshal(data, &token)
}

func (c *Client) DeleteToken(tokenStr string) error {
	_, err := c.do("DELETE", "/auth-app/tokens?token="+tokenStr, nil)
	return err
}

// Store API (optional — returns error on OpenCloud)

func (c *Client) GetStoreInfo() (*StoreInfo, error) {
	data, err := c.do("GET", "/api/v0/store/info", nil)
	if err != nil {
		return nil, err
	}
	var info StoreInfo
	return &info, json.Unmarshal(data, &info)
}

func (c *Client) GetStoreJobs() ([]StoreJob, error) {
	data, err := c.do("GET", "/api/v0/store/jobs", nil)
	if err != nil {
		return nil, err
	}
	var resp struct{ Jobs []StoreJob `json:"jobs"` }
	return resp.Jobs, json.Unmarshal(data, &resp)
}

func (c *Client) InjectStoreJob(serviceID int, parameter string) (int64, error) {
	data, err := c.do("POST", "/api/v0/store/jobs", map[string]any{
		"service_id": serviceID,
		"parameter":  parameter,
	})
	if err != nil {
		return 0, err
	}
	var resp struct{ JID int64 `json:"jid"` }
	return resp.JID, json.Unmarshal(data, &resp)
}

func (c *Client) ResetStoreJob(jid int64) error {
	_, err := c.do("POST", fmt.Sprintf("/api/v0/store/jobs/%d/reset", jid), nil)
	return err
}

func (c *Client) GetStoreServices() ([]StoreService, error) {
	data, err := c.do("GET", "/api/v0/store/services", nil)
	if err != nil {
		return nil, err
	}
	var resp struct{ Services []StoreService `json:"services"` }
	return resp.Services, json.Unmarshal(data, &resp)
}

func (c *Client) GetJobs() ([]Job, error) {
	data, err := c.do("GET", "/api/v0/jobs/all", nil)
	if err != nil {
		// Fallback for non-admin
		data, err = c.do("GET", "/api/v0/jobs", nil)
		if err != nil {
			return nil, err
		}
	}
	var resp struct{ Jobs []Job `json:"jobs"` }
	return resp.Jobs, json.Unmarshal(data, &resp)
}
