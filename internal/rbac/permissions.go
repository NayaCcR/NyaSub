package rbac

type Role string

const (
	SuperAdmin Role = "super_admin"
	Admin      Role = "admin"
	Member     Role = "member"
	Guest      Role = "guest"
)

func Allows(role Role, permission string) bool {
	if role == SuperAdmin || role == Admin {
		return true
	}
	if role != Member {
		return false
	}
	return permission == "subscription_view" || permission == "sync_execute"
}
