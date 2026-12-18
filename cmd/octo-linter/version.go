package main

// VERSION is the application version. It is used with the 'version' subcommand. Builds of releases set it to the tag
// with '-ldflags "-X main.VERSION=..."', so it is a variable, and the value here is for other builds.
//
//nolint:gochecknoglobals
var VERSION = "3.10.2"
