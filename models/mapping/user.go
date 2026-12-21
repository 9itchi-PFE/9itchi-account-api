package mapping

import (
	"9itchi-account-api/models/api"
	"9itchi-account-api/models/db"
)

func UserToResponse(u *db.User) api.UserResponse {
	res := api.UserResponse{
		ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role, Status: u.Status, Language: u.Language,
		CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt, LastLoginAt: u.LastLoginAt, LastActiveAt: u.LastActiveAt,
	}
	res.School, res.Phone, res.City = str(u.School), str(u.Phone), str(u.City)
	res.Speciality, res.Year, res.LinkedIn, res.GitHub = str(u.Speciality), str(u.Year), str(u.LinkedIn), str(u.GitHub)
	res.HasPhoto = u.HasPhoto
	return res
}

// UserToAdminResponse is UserToResponse plus the first touch, for the admin routes.
func UserToAdminResponse(u *db.User) api.UserResponse {
	res := UserToResponse(u)
	res.FirstTouch = FirstTouchOf(u)
	return res
}

// FirstTouchOf reads the saved first touch of a user; nil when there is none.
func FirstTouchOf(u *db.User) *api.FirstTouch {
	t := api.FirstTouch{
		Referrer: str(u.FirstReferrer), UTMSource: str(u.FirstUTMSource), UTMMedium: str(u.FirstUTMMedium),
		UTMCampaign: str(u.FirstUTMCampaign), Landing: str(u.FirstLanding),
	}
	if t == (api.FirstTouch{}) {
		return nil
	}
	return &t
}

func UserToInternal(u *db.User) api.InternalUserResponse {
	return api.InternalUserResponse{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role, Status: u.Status, Language: u.Language, EmailVerified: u.EmailVerified}
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
