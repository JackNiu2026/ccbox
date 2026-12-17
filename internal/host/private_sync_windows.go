package host

// A Windows directory cannot be flushed like a Unix directory. The file
// itself was flushed before publication.
func flushPrivateDirectory(string) error { return nil }
