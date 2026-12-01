package main

import (
	"fmt"
	"math"
	"net/url"
	"os"
	"strconv"

	"hw2-user-manager/integrations"

	"golang.org/x/time/rate"
)

type config struct {
	rateLimit rate.Limit
	rateBurst int
	audit     integrations.AuditConfig
}

func loadConfig() (config, error) {
	requestsPerSecond, err := strconv.ParseFloat(envOrDefault("RATE_LIMIT", "1000"), 64)
	if err != nil || math.IsNaN(requestsPerSecond) || math.IsInf(requestsPerSecond, 0) || requestsPerSecond <= 0 {
		return config{}, fmt.Errorf("RATE_LIMIT must be a positive finite number")
	}

	burst, err := strconv.Atoi(envOrDefault("RATE_BURST", "100"))
	if err != nil || burst <= 0 {
		return config{}, fmt.Errorf("RATE_BURST must be a positive integer")
	}

	endpoint, err := url.Parse(envOrDefault("S3_ENDPOINT", "http://localhost:9000"))
	if err != nil || !validS3Endpoint(endpoint) {
		return config{}, fmt.Errorf("S3_ENDPOINT must be an HTTP or HTTPS origin")
	}

	accessKey := os.Getenv("S3_ACCESS_KEY")
	secretKey := os.Getenv("S3_SECRET_KEY")
	if accessKey == "" || secretKey == "" {
		return config{}, fmt.Errorf("S3_ACCESS_KEY and S3_SECRET_KEY are required")
	}

	return config{
		rateLimit: rate.Limit(requestsPerSecond),
		rateBurst: burst,
		audit: integrations.AuditConfig{
			Endpoint:  endpoint.Host,
			TLS:       endpoint.Scheme == "https",
			AccessKey: accessKey,
			SecretKey: secretKey,
			Bucket:    envOrDefault("S3_BUCKET", "user-audit"),
		},
	}, nil
}

func validS3Endpoint(endpoint *url.URL) bool {
	return (endpoint.Scheme == "http" || endpoint.Scheme == "https") &&
		endpoint.Hostname() != "" &&
		endpoint.User == nil &&
		(endpoint.Path == "" || endpoint.Path == "/") &&
		endpoint.RawQuery == "" &&
		endpoint.Fragment == ""
}

func envOrDefault(name, fallback string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	return fallback
}
