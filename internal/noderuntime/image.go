package noderuntime

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	NodeVersionsLabel    = "com.ourplatform.node-versions"
	PackageManagersLabel = "com.ourplatform.package-managers"
	preferredMajor       = 24
	maxLabelEntries      = 8
)

var (
	exactVersionPattern   = regexp.MustCompile(`^([1-9][0-9])\.([0-9]{1,4})\.([0-9]{1,4})$`)
	packageManagerPattern = regexp.MustCompile(`^([a-z][a-z0-9-]{0,31})@([0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4})$`)
)

type Image struct {
	majors          []int
	versions        map[int]version
	packageManagers map[string]string
}

func ImageFromLabels(labels map[string]string) Image {
	var img Image
	img.majors, img.versions = parseNodeVersions(labels[NodeVersionsLabel])
	img.packageManagers = parsePackageManagers(labels[PackageManagersLabel])
	return img
}

func (img Image) StatesNode() bool {
	return len(img.majors) > 0
}

func (img Image) defaultMajor() int {
	if _, ok := img.versions[preferredMajor]; ok {
		return preferredMajor
	}
	return img.majors[len(img.majors)-1]
}

func (img Image) highestMajor() int {
	return img.majors[len(img.majors)-1]
}

func (img Image) majorList() string {
	parts := make([]string, 0, len(img.majors))
	for _, major := range img.majors {
		parts = append(parts, strconv.Itoa(major))
	}
	return strings.Join(parts, ", ")
}

func parseNodeVersions(label string) ([]int, map[int]version) {
	fields := strings.Fields(label)
	if len(fields) == 0 || len(fields) > maxLabelEntries {
		return nil, nil
	}
	versions := make(map[int]version, len(fields))
	majors := make([]int, 0, len(fields))
	for _, field := range fields {
		match := exactVersionPattern.FindStringSubmatch(field)
		if match == nil {
			return nil, nil
		}
		var v version
		for i := range v {
			v[i], _ = strconv.Atoi(match[i+1])
		}
		if _, duplicate := versions[v[0]]; duplicate {
			return nil, nil
		}
		versions[v[0]] = v
		majors = append(majors, v[0])
	}
	slices.Sort(majors)
	return majors, versions
}

func parsePackageManagers(label string) map[string]string {
	fields := strings.Fields(label)
	if len(fields) == 0 || len(fields) > maxLabelEntries {
		return nil
	}
	out := make(map[string]string, len(fields))
	for _, field := range fields {
		match := packageManagerPattern.FindStringSubmatch(field)
		if match == nil {
			return nil
		}
		if _, duplicate := out[match[1]]; duplicate {
			return nil
		}
		out[match[1]] = match[2]
	}
	return out
}
