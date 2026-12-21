package services

import (
	"9itchi-account-api/core"
	"9itchi-account-api/pkg/google"
	"9itchi-account-api/pkg/linkedin"
	"9itchi-account-api/pkg/mailgun"
	"9itchi-account-api/pkg/microsoft"
	"9itchi-account-api/pkg/mux"
	"9itchi-account-api/pkg/notification"
	"9itchi-account-api/pkg/payments"
	"9itchi-account-api/pkg/peers"
	"9itchi-account-api/repositories"
	"9itchi-account-api/utils"

	"go.uber.org/zap"
)

// Services holds service implementations and the peer clients they call.
type Services struct {
	Auth     AuthService
	User     UserService
	Note     NoteService
	Photo    PhotoService
	School   SchoolService
	Exempt   VerificationExemptionService
	Tutorial TutorialService
	Activity ActivityService
	Clients  *Clients
}

// Clients holds one HTTP client per peer service (singletons, 50s timeout).
type Clients struct {
	Notification *notification.Client
	Payments     *payments.Client
}

func InitServices(config utils.AppConfig, repos *repositories.Repositories) *Services {
	var googleOAuth core.GoogleOAuth
	if config.GoogleClientID != "" && config.GoogleClientSecret != "" {
		googleOAuth = google.New(config.GoogleClientID, config.GoogleClientSecret, config.GoogleRedirectURL)
	}
	var linkedinOAuth core.OAuthProvider
	if config.LinkedInClientID != "" && config.LinkedInClientSecret != "" {
		linkedinOAuth = linkedin.New(config.LinkedInClientID, config.LinkedInClientSecret, config.LinkedInRedirectURL)
	}
	var microsoftOAuth core.OAuthProvider
	if config.MicrosoftClientID != "" && config.MicrosoftClientSecret != "" {
		microsoftOAuth = microsoft.New(config.MicrosoftClientID, config.MicrosoftClientSecret, config.MicrosoftRedirectURL)
	}
	var videos core.VideoHost
	if config.MuxTokenID != "" && config.MuxTokenSecret != "" {
		videos = mux.New(config.MuxTokenID, config.MuxTokenSecret)
	} else {
		utils.Logger.Info("mux not configured: tutorial uploads are disabled")
	}
	var mailer core.Mailer = core.NoopMailer{}
	if config.MailgunAPIKey != "" && config.MailgunDomain != "" {
		mailer = core.AsyncMailer{
			Mailer: mailgun.New(mailgun.Config{
				APIKey:    config.MailgunAPIKey,
				Domain:    config.MailgunDomain,
				FromEmail: config.MailgunFromEmail,
				APIBase:   config.MailgunAPIBase,
				RateLimit: config.MailgunRateLimit,
			}, resetCodeTTL),
			OnError: func(err error) { utils.Logger.Error("forgot mail", zap.Error(err)) },
		}
	} else {
		utils.Logger.Info("mailgun not configured: password reset mails are disabled")
	}
	// statistics-api keeps a bare id per student for attribution: asked last, and only once STATISTICS_API_URL is set
	// (so a deployment that does not have the erase route yet still deletes accounts).
	erasers := []core.UserEraser{
		peers.NewEraser("email", config.EmailAPIURL, config.InternalAPIKey),
		peers.NewEraser("resume", config.ResumeAPIURL, config.InternalAPIKey),
		peers.NewEraser("job", config.JobAPIURL, config.InternalAPIKey),
		peers.NewEraser("notification", config.NotificationAPIURL, config.InternalAPIKey),
		peers.NewEraser("chat", config.ChatAPIURL, config.InternalAPIKey),
		peers.NewEraser("tracker", config.TrackerAPIURL, config.InternalAPIKey),
		peers.NewEraser("payments", config.PaymentsAPIURL, config.InternalAPIKey),
	}
	if config.StatisticsAPIURL != "" {
		erasers = append(erasers, peers.NewEraser("statistics", config.StatisticsAPIURL, config.InternalAPIKey))
	}
	trackingKey := TrackingKey(config.TrackingIDKey, config.SecretKey)
	return &Services{
		Auth: NewAuthService(config, repos.User, repos.Auth, repos.Store, repos.Exemption, mailer, googleOAuth, linkedinOAuth, microsoftOAuth, core.NewPublisher(config.RabbitMQURL)),
		// Email first, so that nothing scheduled leaves while the rest goes; payments last, it only stops the renewal.
		User:     NewUserService(repos.User, repos.Auth, repos.Store, repos.Exemption, trackingKey, erasers...),
		Activity: NewActivityService(repos.Activity, repos.User, trackingKey),
		Note:     NewNoteService(repos.Note, repos.User),
		Photo:    NewPhotoService(repos.Photo),
		School:   NewSchoolService(repos.School),
		Exempt:   NewVerificationExemptionService(repos.Exemption),
		Tutorial: NewTutorialService(repos.Tutorial, videos, config.FrontendURL),
		Clients: &Clients{
			Notification: notification.New(config.NotificationAPIURL, config.InternalAPIKey),
			Payments:     payments.New(config.PaymentsAPIURL, config.InternalAPIKey),
		},
	}
}
