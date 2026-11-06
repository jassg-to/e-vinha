package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	FirebaseProjectID string
	FrontendOrigins   []string
	CORSPreviewPrefix string
	Port              string
}

func Load() (*Config, error) {
	projectID := os.Getenv("FIREBASE_PROJECT_ID")
	if projectID == "" {
		return nil, fmt.Errorf("FIREBASE_PROJECT_ID is required")
	}

	originsRaw := os.Getenv("FRONTEND_ORIGINS")
	if originsRaw == "" {
		return nil, fmt.Errorf("FRONTEND_ORIGINS is required")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "5172"
	}

	origins := strings.Split(originsRaw, ",")
	for i, o := range origins {
		origins[i] = strings.TrimSpace(o)
	}

	return &Config{
		FirebaseProjectID: projectID,
		FrontendOrigins:   origins,
		CORSPreviewPrefix: os.Getenv("CORS_PREVIEW_PREFIX"),
		Port:              port,
	}, nil
}
