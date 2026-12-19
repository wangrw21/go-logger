// Copyright (c) 2023, donnie <donnie4w@gmail.com>
// All rights reserved.
// Use of t source code is governed by a BSD-style
// license that can be found in the LICENSE file.
//
// github.com/donnie4w/gofer/keystore

package keystore

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"time"

	"github.com/donnie4w/gofer/util"
)

var (
	defaultPriKey string
	defaultPubKey string
	ServerCrt     string
	ServerKey     string
)

func init() {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}

	defaultPriKey = string(pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
	}))
	publicKeyBytes, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		panic(err)
	}
	defaultPubKey = string(pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: publicKeyBytes,
	}))

	certificateTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "localhost"},
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
	}
	certificateBytes, err := x509.CreateCertificate(rand.Reader, certificateTemplate, certificateTemplate, &privateKey.PublicKey, privateKey)
	if err != nil {
		panic(err)
	}

	ServerCrt = string(pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certificateBytes,
	}))
	ServerKey = defaultPriKey
}

func RsaEncrypt(msg []byte, publickeypath string) (cipherText []byte, err error) {
	defer _recovr()
	var buf []byte
	if publickeypath != "" {
		if util.IsFileExist(publickeypath) {
			if buf, err = os.ReadFile(publickeypath); err != nil {
				return
			}
		} else {
			err = errors.New(publickeypath + " not exist")
			return
		}
	} else {
		buf = []byte(defaultPubKey)
	}
	return RsaEncryptByBytes(msg, buf)
}

func RsaEncryptByBytes(msg []byte, publickeyBs []byte) (cipherText []byte, err error) {
	defer _recovr()
	pubDecodeBlock, _ := pem.Decode(publickeyBs)
	if parsePublicKey, e := x509.ParsePKIXPublicKey(pubDecodeBlock.Bytes); e == nil {
		publicKey := parsePublicKey.(*rsa.PublicKey)
		cipherText, err = rsa.EncryptPKCS1v15(rand.Reader, publicKey, msg)
	}
	return
}

func RsaDecrypt(cipherText []byte, privatekeypath string) (msg []byte, err error) {
	defer _recovr()
	var buf []byte
	if privatekeypath != "" {
		if util.IsFileExist(privatekeypath) {
			if buf, err = os.ReadFile(privatekeypath); err != nil {
				return
			}
		} else {
			err = errors.New(privatekeypath + " not exist")
			return
		}
	} else {
		buf = []byte(defaultPriKey)
	}
	return RsaDecryptByBytes(cipherText, buf)
}

func RsaDecryptByBytes(cipherText []byte, privateBs []byte) (msg []byte, err error) {
	defer _recovr()
	priDecodeBlock, _ := pem.Decode(privateBs)
	if privateKey, e := x509.ParsePKCS1PrivateKey(priDecodeBlock.Bytes); e == nil {
		msg, err = rsa.DecryptPKCS1v15(rand.Reader, privateKey, cipherText)
	}
	return
}

func _recovr() {
	if err := recover(); err != nil {
	}
}
