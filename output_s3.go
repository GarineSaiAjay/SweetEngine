package sweetengine

import "log"

// NewS3Output will write captures to S3. It is not implemented yet.
func NewS3Output(pathTemplate string, config *FileOutputConfig) *FileOutput {
	log.Fatal("s3:// output is not yet available in SweetEngine")
	return nil
}
