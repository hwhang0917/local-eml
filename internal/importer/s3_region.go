package importer

import (
	"fmt"
	"regexp"
	"strings"
)

// awsRegionShape matches every AWS partition's region naming
// (us-east-1, us-gov-west-1, cn-north-1, us-isob-east-1, eusc-de-east-1),
// with no leading zero in the number. It is a shape check, not a list, so a
// region AWS opens after this build still passes.
var awsRegionShape = regexp.MustCompile(`^(?:[a-z]{2}(?:-(?:gov|iso[a-z]?))?|eusc-[a-z]{2})-[a-z]+-[1-9][0-9]*$`)

var leadingZeros = regexp.MustCompile(`-0+([0-9])`)

// CheckRegion reports a region that cannot be an AWS region. The SDK builds
// the host name from the region, so a typo such as "ap-northeast-02" turns
// into a host that doesn't exist and surfaces only as a vague retry error.
// With a custom endpoint any region is accepted: S3-compatible services name
// their regions freely. An empty region is fine too (the SDK's default
// chain picks one).
func CheckRegion(region, endpoint string) error {
	if region == "" || endpoint != "" {
		return nil
	}
	if awsRegionShape.MatchString(region) {
		return nil
	}
	fixed := strings.ToLower(strings.Join(strings.FieldsFunc(region, func(r rune) bool {
		return r == ' ' || r == '_' || r == '-'
	}), "-"))
	fixed = leadingZeros.ReplaceAllString(fixed, "-$1")
	if fixed != region && awsRegionShape.MatchString(fixed) {
		return fmt.Errorf("invalid AWS region %q: did you mean %q?", region, fixed)
	}
	return fmt.Errorf("invalid AWS region %q: expected a name like ap-northeast-2", region)
}
