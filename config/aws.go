package config

import "github.com/kelseyhightower/envconfig"

type AWS struct {
	Bucket            string `split_words:"true"`
	AccessKeyID       string `split_words:"true"`
	SecretAccessKeyID string `split_words:"true"`
	Region            string `split_words:"true"`
}

func LoadAWS() AWS {
	var aws AWS
	envconfig.MustProcess("AWS", &aws)
	return aws
}

type StorageConfig struct {
	Driver string
	Region string
	Bucket string
}

func NewStorage(aws AWS) StorageConfig {
	driver := env("STORAGE_DRIVER", "")
	if driver == "" {
		driver = "local"
		if aws.Bucket != "" {
			driver = "s3"
		}
	}
	return StorageConfig{Driver: driver, Region: aws.Region, Bucket: aws.Bucket}
}
