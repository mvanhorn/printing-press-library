package cli

import "testing"

func TestRedditNamePatterns(t *testing.T) {
	long := "__printing_press_invalid__"
	if redditUsername.MatchString(long) || subredditName.MatchString(long) || redditUsername.MatchString("a b") {
		t.Fatal("accepted an impossible name")
	}
	if !redditUsername.MatchString("spammer_account") || !subredditName.MatchString("mysubreddit") {
		t.Fatal("rejected a valid name")
	}
}
