package app

import (
	"errors"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// The account menu opens and closes with mouse and keyboard without rebuilding the page underneath it.
func TestAccountMenu(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &qqmusic.Profile{UserID: 1, Nickname: "小明"}
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	revision := a.viewChanges.Peek()

	if err := tt.Click("小明"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.accountMenuOpen().Peek() || !tt.HasText("退出登录") {
		t.Fatalf("menu not open: %v", a.accountMenuOpen().Peek())
	}
	if tt.Focused("我的主页") {
		t.Fatal("opening with the mouse focused the first item")
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !tt.Focused("我的主页") {
		t.Fatal("Down did not move from the menu to the first item")
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !tt.Focused("退出登录") {
		t.Fatal("Down did not move to signing out")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.accountMenuOpen().Peek() {
		t.Fatal("Escape left the menu open")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.accountMenuOpen().Peek() || !tt.Focused("我的主页") {
		t.Fatal("opening from the keyboard did not focus the first item")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	tt.Click("小明")
	tt.Frame()
	tt.Click("小明")
	tt.Frame()
	if a.accountMenuOpen().Peek() {
		t.Fatal("a second click left the menu open")
	}
	if a.viewChanges.Peek() != revision {
		t.Fatal("opening and closing the account menu refreshed the page underneath")
	}
}

// 我的主页 in the account menu opens the page of who is signed in and puts
// the menu away.
func TestAccountMenuOpensOwnPage(t *testing.T) {
	detail, playlists := userDetail, userPlaylists
	defer func() { userDetail, userPlaylists = detail, playlists }()
	userDetail = func(id int64) (*qqmusic.User, error) { return &qqmusic.User{UserID: id, Nickname: "小明"}, nil }
	userPlaylists = func(int64) ([]qqmusic.Playlist, []qqmusic.Playlist, error) { return nil, nil, nil }

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &qqmusic.Profile{UserID: 42, Nickname: "小明"}
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	tt.Click("小明")
	tt.Frame()
	if err := tt.Click("我的主页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageUser || a.route.id != 42 {
		t.Fatalf("route = %+v, want the page of user 42", a.route)
	}
	if a.accountMenuOpen().Peek() {
		t.Fatal("the menu stayed open")
	}
}

// fakeSubscriptions answers for the artists and podcasts the listener
// follows, and tells on each time they are asked for.
func fakeSubscriptions(t *testing.T) chan struct{} {
	asked := make(chan struct{}, 8)
	ars, pods := followedArtists, subscribedPodcasts
	membership := userMembership
	expiry := userMembershipExpiry
	dates := userMembershipDates
	t.Cleanup(func() {
		followedArtists, subscribedPodcasts, userMembership, userMembershipExpiry, userMembershipDates = ars, pods, membership, expiry, dates
	})
	followedArtists = func() ([]qqmusic.ArtistProfile, error) { asked <- struct{}{}; return nil, nil }
	subscribedPodcasts = func() ([]qqmusic.Podcast, error) { return nil, nil }
	userMembership = func() (qqmusic.Membership, error) { return qqmusic.MembershipGreen, nil }
	userMembershipExpiry = func(qqmusic.Membership) (string, error) { return "2027-06-30", nil }
	userMembershipDates = func() (string, string, error) { return "2027-06-30", "", nil }
	return asked
}

// ownPageApp is signed in as user 9, whose page has what they follow.
func ownPageApp() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &qqmusic.Profile{UserID: 9, Nickname: "听歌的人"}
	user := qqmusic.User{UserID: 9, Nickname: "听歌的人", Signature: "在音乐里，寻找同路的人。", Follows: 12, Followeds: 24}
	a.users[9] = &userData{
		user:      &user,
		playlists: []qqmusic.Playlist{{ID: 30, Name: "通勤路上", TrackCount: 40}},
		artists:   []qqmusic.ArtistProfile{{Artist: qqmusic.Artist{ID: 7, Name: "MyGO!!!!!"}}, {Artist: qqmusic.Artist{ID: 10, Name: "Ave Mujica"}}},
		podcasts: []qqmusic.Podcast{
			{ID: 5, Name: "夜航电台", DJ: qqmusic.User{Nickname: "主播"}, ProgramCount: 120, Description: "每晚陪你说说话。"},
			{ID: 6, Name: "通勤十分钟", ProgramCount: 48},
		},
		artistsShown: true, podcastsShown: true,
		membership:   qqmusic.MembershipGreen,
		memberExpiry: "2027-06-30",
	}
	return a
}

// The listener's own page asks again for what they follow each time it
// shows, as they may have followed someone since, and a followed artist
// opens their page.
func TestOwnPageFollows(t *testing.T) {
	asked := fakeSubscriptions(t)
	a := ownPageApp()
	a.open(route{page: pageUser, id: 9})
	wait(t, asked, "the artists followed")
	tt := ui.NewTester(a.view, 1200, 1200)
	tt.Frame()
	if err := tt.Click("Ave Mujica"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageArtist || a.route.id != 10 {
		t.Fatalf("route = %+v, want the page of artist 10", a.route)
	}
	a.users[9].subsLoading = 0 // what was asked for has landed
	a.back()
	wait(t, asked, "the artists followed, again")
}

// Someone else's page doesn't ask for what the listener follows, nor shows
// it.
func TestOthersPageHidesFollows(t *testing.T) {
	asked := fakeSubscriptions(t)
	a := ownPageApp()
	a.profile = &qqmusic.Profile{UserID: 1}
	a.open(route{page: pageUser, id: 9})
	tt := ui.NewTester(a.view, 1200, 1200)
	tt.Frame()
	if len(asked) > 0 {
		t.Fatal("asked for what the listener follows")
	}
	if err := tt.Click("Ave Mujica"); err == nil {
		t.Fatal("the listener's artists showed on someone else's page")
	}
}

// The listener's own page asks for no frames once shown.
func TestOwnPageFrameBudget(t *testing.T) {
	fakeSubscriptions(t)
	a := ownPageApp()
	a.open(route{page: pageUser, id: 9})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Error("the page asks for frames while idle")
	}
}

// With NM_FRAMES set, saves the listener's own page, scrolled to what they
// follow, in the light and the dark.
func TestOwnPageFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	fakeSubscriptions(t)
	for _, dark := range []bool{false, true} {
		a := ownPageApp()
		a.open(route{page: pageUser, id: 9})
		tt := ui.NewTester(a.view, 1200, 1200)
		tt.SetDark(dark)
		tt.Advance(time.Second)
		tt.Frame()
		name := "user-own.png"
		if dark {
			name = "user-own-dark.png"
		}
		f, _ := os.Create(filepath.Join(dir, name))
		png.Encode(f, tt.Image())
		f.Close()
	}
}

// With NM_FRAMES set, saves the profile heading with short and wrapping names in both appearances.
func TestOwnPageHeaderFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	fakeSubscriptions(t)
	for _, tc := range []struct {
		name     string
		nickname string
		level    qqmusic.Membership
		width    int
	}{
		{"compact", "Amamiya", qqmusic.MembershipGreen, 1000},
		{"narrow", "Amamiya", qqmusic.MembershipSuper, 800},
		{"long", "Amamiya 在音乐里寻找同路的人", qqmusic.MembershipGreen, 800},
	} {
		for _, dark := range []bool{false, true} {
			a := ownPageApp()
			d := a.users[9]
			d.user.Nickname, d.user.Signature, d.membership = tc.nickname, "", tc.level
			a.route = route{page: pageUser, id: 9}
			tt := ui.NewTester(a.view, float32(tc.width), 700)
			tt.SetDark(dark)
			tt.Advance(time.Second)
			tt.Frame()
			name := "profile-" + tc.name
			if dark {
				name += "-dark"
			}
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				f.Close()
				t.Fatal(err)
			}
			f.Close()
		}
	}
}

// With NM_FRAMES set, saves the account menu entering, settled, and leaving in both appearances.
func TestAccountMenuFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.profile = &qqmusic.Profile{UserID: 1, Nickname: "小明"}
		tt := ui.NewTester(a.view, 1000, 600)
		tt.SetDark(dark)
		tt.Frame()
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		save := func(state string) {
			img := tt.Image()
			s := float32(img.Bounds().Dx()) / 1000
			crop := image.Rect(0, int(400*s), int((sidebarWidth+20)*s), img.Bounds().Dy())
			out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
			draw.Draw(out, out.Bounds(), img, crop.Min, draw.Src)
			f, err := os.Create(filepath.Join(dir, "account-"+appearance+"-"+state+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, out)
			closeErr := f.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("save frame: %v, %v", err, closeErr)
			}
		}
		if err := tt.Click("小明"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(32 * time.Millisecond)
		save("entering")
		tt.Advance(time.Second)
		save("open")
		if err := tt.Click("小明"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(32 * time.Millisecond)
		save("leaving")
	}
}

// Opening the account's page refreshes membership, and a failed result can be retried.
func TestOwnMembershipRefreshAndRetry(t *testing.T) {
	fakeSubscriptions(t)
	old := userMembership
	t.Cleanup(func() { userMembership = old })
	asked := make(chan struct{}, 4)
	userMembership = func() (qqmusic.Membership, error) {
		asked <- struct{}{}
		return qqmusic.MembershipGreen, nil
	}
	a := ownPageApp()
	a.open(route{page: pageUser, id: 9})
	wait(t, asked, "membership status")
	d := a.users[9]
	a.acceptMembership(9, d, qqmusic.MembershipGreen, nil)
	if d.membership != qqmusic.MembershipGreen || d.memberLoading || d.memberErr {
		t.Fatalf("membership result not applied: %+v", d)
	}
	a.acceptMembership(9, d, qqmusic.MembershipUnknown, errors.New("offline"))
	tt := ui.NewTester(a.view, 1000, 800)
	tt.Frame()
	if err := tt.Click("重试会员状态"); err != nil {
		t.Fatal(err)
	}
	wait(t, asked, "membership retry")
	if !d.memberLoading || d.memberErr {
		t.Fatal("retry did not restart membership query")
	}
}

// A result from the previous sign-in cannot replace the current account's membership.
func TestMembershipRejectsOldAccount(t *testing.T) {
	a := ownPageApp()
	old := a.users[9]
	oldMembership := old.membership
	fresh := &userData{membership: qqmusic.MembershipFree}
	a.users[9] = fresh
	a.acceptMembership(9, old, qqmusic.MembershipSuper, nil)
	if fresh.membership != qqmusic.MembershipFree || old.membership != oldMembership {
		t.Fatal("accepted a result for the replaced account page")
	}
	a.profile = nil
	a.acceptMembership(9, fresh, qqmusic.MembershipSuper, nil)
	if fresh.membership != qqmusic.MembershipFree {
		t.Fatal("accepted a signed-out membership result")
	}
}

// Expiry failures keep the membership tier and can be retried without accepting an old account's result.
func TestMembershipExpiryRetryAndAccountChange(t *testing.T) {
	fakeSubscriptions(t)
	asked := make(chan struct{}, 1)
	userMembershipExpiry = func(level qqmusic.Membership) (string, error) {
		asked <- struct{}{}
		return "2027-06-30", nil
	}
	a := ownPageApp()
	d := a.users[9]
	a.acceptMembershipExpiry(9, d, qqmusic.MembershipGreen, "", errors.New("offline"))
	if !d.expiryErr || d.membership != qqmusic.MembershipGreen {
		t.Fatal("expiry failure changed the membership tier or was not recorded")
	}
	a.route = route{page: pageUser, id: 9}
	tt := ui.NewTester(a.view, 1000, 800)
	tt.Frame()
	if err := tt.Click("重试到期时间"); err != nil {
		t.Fatal(err)
	}
	wait(t, asked, "membership expiry retry")
	if !d.expiryLoading || d.expiryErr {
		t.Fatal("expiry retry did not start")
	}
	a.users[9] = &userData{membership: qqmusic.MembershipFree}
	a.acceptMembershipExpiry(9, d, qqmusic.MembershipGreen, "2028-01-01", nil)
	if d.memberExpiry != "2027-06-30" {
		t.Fatal("accepted expiry from the previous account")
	}
}

// A membership-status failure still requests expiry dates from the separate client endpoint.
func TestMembershipStatusFailureStillRequestsDates(t *testing.T) {
	fakeSubscriptions(t)
	asked := make(chan struct{}, 1)
	userMembershipDates = func() (string, string, error) {
		asked <- struct{}{}
		return "2027-06-30", "2028-01-01", nil
	}
	a := ownPageApp()
	d := a.users[9]
	a.acceptMembership(9, d, qqmusic.MembershipUnknown, errors.New("status unavailable"))
	wait(t, asked, "independent membership dates")
	if !d.memberErr || !d.expiryLoading {
		t.Fatal("status failure did not start the independent date request")
	}
}
