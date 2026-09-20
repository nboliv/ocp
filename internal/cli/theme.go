package cli

import "charm.land/huh/v2"

// ocpTheme is the single theme every prompt shares, so the select, the
// confirmations and the creation form cannot drift apart visually.
//
// It is the huh function rather than a fixed palette: huh resolves dark or
// light from the terminal, so each prompt still lands on the right side.
var ocpTheme huh.ThemeFunc = huh.ThemeCharm
