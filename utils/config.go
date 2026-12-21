package utils

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

type AppConfig struct {
	Port        int
	Environment string
	// DatabaseURL is the PostgreSQL connection string (env DATABASE_URL). Never log it.
	DatabaseURL string
	// SecretKey signs JWTs (HS256), EncryptionKey wraps them with AES-GCM. Shared by every service.
	SecretKey     string
	EncryptionKey string
	// InternalAPIKey is the shared secret for service-to-service calls (env INTERNAL_API_KEY).
	InternalAPIKey string
	// InternalAPIKeyRequired (env INTERNAL_API_KEY_REQUIRED, default true); false = log and allow.
	InternalAPIKeyRequired bool
	// Peer service base URLs.
	NotificationAPIURL string
	PaymentsAPIURL     string
	// The other services that keep data about a user: each erases its part when an account is deleted.
	ResumeAPIURL  string
	EmailAPIURL   string
	JobAPIURL     string
	ChatAPIURL    string
	TrackerAPIURL string
	// StatisticsAPIURL (env STATISTICS_API_URL, empty = not asked) detaches the student's id from the attribution numbers.
	StatisticsAPIURL string
	// TrackingIDKey (env TRACKING_ID_KEY) keys the pseudonymous tracking id of each student; empty = derived from SecretKey.
	TrackingIDKey string
	// RabbitMQURL is the event broker. Empty: events are only logged.
	RabbitMQURL string
	// AdminEmail/AdminPassword optionally bootstrap the first admin at startup (env ADMIN_EMAIL, ADMIN_PASSWORD). Never log them.
	AdminEmail    string
	AdminPassword string
	// Google sign-in is disabled (503) while GoogleClientID or GoogleClientSecret is empty. Never log the secret.
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string
	// LinkedIn sign-in is disabled (503) while LinkedInClientID or LinkedInClientSecret is empty. Never log the secret.
	LinkedInClientID     string
	LinkedInClientSecret string
	LinkedInRedirectURL  string
	// Microsoft sign-in is disabled (503) while MicrosoftClientID or MicrosoftClientSecret is empty. Never log the secret.
	MicrosoftClientID     string
	MicrosoftClientSecret string
	MicrosoftRedirectURL  string
	// FrontendURL is where the Google, LinkedIn and Microsoft callbacks send the browser (tokens in the URL fragment).
	FrontendURL string
	// Mailgun sends password reset mails; disabled (NoopMailer) while the API key or domain is empty. Never log the key.
	MailgunAPIKey    string
	MailgunDomain    string
	MailgunFromEmail string
	MailgunAPIBase   string
	MailgunRateLimit int
	// Mux hosts the tutorial videos; uploads are disabled (503) while the token id or secret is empty. Never log the secret.
	MuxTokenID     string
	MuxTokenSecret string
}

// LoadConfig loads configuration from environment variables.
func LoadConfig() AppConfig {
	defer lockConfig()()
	viper.AutomaticEnv()
	return AppConfig{
		Port:                   getIntWithDefault("PORT", 8081),
		Environment:            getStringWithDefault("ENVIRONMENT", "development"),
		DatabaseURL:            getStringWithDefault("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/users?sslmode=disable"),
		SecretKey:              getStringWithDefault("ITCHI_SECRET_KEY", ""),
		EncryptionKey:          getStringWithDefault("ITCHI_ENCRYPTION_KEY", ""),
		InternalAPIKey:         getStringWithDefault("INTERNAL_API_KEY", ""),
		InternalAPIKeyRequired: getBoolWithDefault("INTERNAL_API_KEY_REQUIRED", true),
		NotificationAPIURL:     getStringWithDefault("NOTIFICATION_API_URL", "http://9itchi-notification-api:8087"),
		PaymentsAPIURL:         getStringWithDefault("PAYMENTS_API_URL", "http://9itchi-payments-api:8089"),
		ResumeAPIURL:           getStringWithDefault("RESUME_API_URL", "http://9itchi-resume-api:8082"),
		EmailAPIURL:            getStringWithDefault("EMAIL_API_URL", "http://9itchi-email-api:8085"),
		JobAPIURL:              getStringWithDefault("JOB_API_URL", "http://9itchi-job-api:8084"),
		ChatAPIURL:             getStringWithDefault("CHAT_API_URL", "http://9itchi-chat-api:8088"),
		TrackerAPIURL:          getStringWithDefault("TRACKER_API_URL", "http://9itchi-tracker-api:8086"),
		StatisticsAPIURL:       getStringWithDefault("STATISTICS_API_URL", ""),
		TrackingIDKey:          getStringWithDefault("TRACKING_ID_KEY", ""),
		RabbitMQURL:            getStringWithDefault("RABBITMQ_URL", ""),
		AdminEmail:             getStringWithDefault("ADMIN_EMAIL", ""),
		AdminPassword:          getStringWithDefault("ADMIN_PASSWORD", ""),
		GoogleClientID:         getStringWithDefault("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret:     getStringWithDefault("GOOGLE_CLIENT_SECRET", ""),
		GoogleRedirectURL:      getStringWithDefault("GOOGLE_REDIRECT_URL", "http://localhost:8081/auth/google/callback"),
		LinkedInClientID:       getStringWithDefault("LINKEDIN_CLIENT_ID", ""),
		LinkedInClientSecret:   getStringWithDefault("LINKEDIN_CLIENT_SECRET", ""),
		LinkedInRedirectURL:    getStringWithDefault("LINKEDIN_REDIRECT_URL", "http://localhost:8081/auth/linkedin/callback"),
		MicrosoftClientID:      getStringWithDefault("MICROSOFT_CLIENT_ID", ""),
		MicrosoftClientSecret:  getStringWithDefault("MICROSOFT_CLIENT_SECRET", ""),
		MicrosoftRedirectURL:   getStringWithDefault("MICROSOFT_REDIRECT_URL", "http://localhost:8081/auth/microsoft/callback"),
		FrontendURL:            getStringWithDefault("FRONTEND_URL", "http://localhost:3000"),
		MailgunAPIKey:          getStringWithDefault("MAILGUN_API_KEY", ""),
		MailgunDomain:          getStringWithDefault("MAILGUN_DOMAIN", ""),
		MailgunFromEmail:       getStringWithDefault("MAILGUN_FROM_EMAIL", ""),
		MailgunAPIBase:         getStringWithDefault("MAILGUN_API_BASE", ""),
		MailgunRateLimit:       getIntWithDefault("MAILGUN_RATE_LIMIT", 10),
		MuxTokenID:             getStringWithDefault("MUX_TOKEN_ID", ""),
		// MUX_API_KEY is the name the token secret already has in the production env file.
		MuxTokenSecret: getStringWithDefault("MUX_TOKEN_SECRET", getStringWithDefault("MUX_API_KEY", "")),
	}
}

// Validate fails fast on an unusable config. Only variable names are reported, never values.
func (c AppConfig) Validate() error {
	if c.Port < 1 {
		return fmt.Errorf("invalid PORT: must be a positive integer")
	}
	var bad []string
	if len(c.SecretKey) < 32 {
		bad = append(bad, "ITCHI_SECRET_KEY (min 32 chars)")
	}
	if len(c.EncryptionKey) < 32 {
		bad = append(bad, "ITCHI_ENCRYPTION_KEY (min 32 chars)")
	}
	if c.DatabaseURL == "" {
		bad = append(bad, "DATABASE_URL")
	}
	if c.InternalAPIKeyRequired && c.InternalAPIKey == "" {
		bad = append(bad, "INTERNAL_API_KEY")
	}
	if len(bad) > 0 {
		return fmt.Errorf("required environment variables are missing or invalid: %s", strings.Join(bad, ", "))
	}
	return nil
}

func getStringWithDefault(key, defaultValue string) string {
	viper.SetDefault(key, defaultValue)
	return viper.GetString(key)
}

func getIntWithDefault(key string, defaultValue int) int {
	viper.SetDefault(key, defaultValue)
	return viper.GetInt(key)
}

func getBoolWithDefault(key string, defaultValue bool) bool {
	viper.SetDefault(key, defaultValue)
	return viper.GetBool(key)
}
