package service_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
	"platform-service/internal/domain/user/service"
	"platform-service/internal/testhelper"
)

func ptr(s string) *string { return &s }

func TestIdentifiers_PhoneNormalization(t *testing.T) {
	ids := service.NewIdentifiers("62")
	for _, raw := range []string{
		"081234567890", "6281234567890", "+6281234567890", "+62 812-3456-7890", "0812 3456 7890", "(0812) 3456.7890",
		"+62 0812 3456 7890", "006281234567890", " 081234567890 ", "62081234567890",
	} {
		assert.Equal(t, "+6281234567890", ids.NormalizePhone(raw), raw)
	}
	assert.Equal(t, "+6591234567", ids.NormalizePhone("+65 9123 4567"), "negara lain")
	for _, bad := range []string{"", "+", "0812", "81234567890", "+0812345678", "0812abc45678", "+62812345678901234", "++6281234567890", "0812;DROP"} {
		assert.Empty(t, ids.NormalizePhone(bad), bad)
	}
}

func TestIdentifiers_Username(t *testing.T) {
	ids := service.NewIdentifiers("62")
	got, err := ids.Build(service.Change{Username: ptr(" Budi.S-1_x ")})
	require.NoError(t, err)
	assert.Equal(t, "budi.s-1_x", got.Username.Value())
	for _, bad := range []string{"ab", "081234567890", "1budi", "budi@x.co", "budi s", "-budi", "büdi", "+62812", "a234567890123456789012345678901234567890123456789012"} {
		_, err := ids.Build(service.Change{Username: ptr(bad)})
		testhelper.AssertDomainError(t, err, constant.CodeUserUsernameInvalid)
	}
}

func TestIdentifiers_Build(t *testing.T) {
	ids := service.NewIdentifiers("62")
	for _, c := range []service.Change{{}, {Email: ptr("")}, {Email: ptr(" "), Phone: ptr(""), Username: ptr("")}} {
		_, err := ids.Build(c)
		testhelper.AssertDomainError(t, err, constant.CodeUserIdentifierRequired)
	}
	for c, code := range map[*service.Change]domainerr.Code{
		{Email: ptr("bukan-email")}: constant.CodeUserEmailInvalid,
		{Phone: ptr("123")}:         constant.CodeUserPhoneInvalid,
	} {
		_, err := ids.Build(*c)
		testhelper.AssertDomainError(t, err, code)
	}
}

func TestIdentifiers_Apply(t *testing.T) {
	ids := service.NewIdentifiers("62")
	now := time.Now()
	built, err := ids.Build(service.Change{Email: ptr("a@b.co"), Username: ptr("budi")})
	require.NoError(t, err)
	u, err := entity.NewUser(entity.NewUserParams{Identifiers: built, Name: "Budi"}, now)
	require.NoError(t, err)
	u.MarkEmailVerified(now)

	changed, err := ids.Apply(u, service.Change{Phone: ptr("0812 3456 7890")}, now)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.NotNil(t, u.EmailVerifiedAt)
	changed, err = ids.Apply(u, service.Change{Email: ptr(" A@B.co ")}, now)
	require.NoError(t, err)
	assert.False(t, changed, "email yang sama")

	changed, err = ids.Apply(u, service.Change{Email: ptr("c@d.co")}, now)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Nil(t, u.EmailVerifiedAt)

	_, err = ids.Apply(u, service.Change{Email: ptr(""), Phone: ptr(""), Username: ptr("")}, now)
	testhelper.AssertDomainError(t, err, constant.CodeUserIdentifierRequired)
	assert.Equal(t, "budi", u.Username.Value(), "gagal = tidak ada yang berubah")
}

func TestIdentifiers_Key(t *testing.T) {
	ids := service.NewIdentifiers("62")
	for _, same := range [][]string{
		{"0812 3456 7890", "+6281234567890", "6281234567890"}, {"A@B.co", " a@b.co "}, {"Budi", "budi "}, {"tidak valid!", " TIDAK VALID! "},
	} {
		for _, v := range same {
			assert.Equal(t, ids.Key(same[0]), ids.Key(v), v)
		}
	}
	assert.NotEqual(t, ids.Key("budi"), ids.Key("budi2"))
}
