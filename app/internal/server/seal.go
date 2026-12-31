package server

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"sync"

	"filippo.io/age"
)

// A backup with a password is an ordinary age file (https://age-encryption.org), so it can also be opened without
// Playtrail: age -d playtrail-backup.zip.age > playtrail-backup.zip

const (
	maxBackupPassword = 1 << 10 // bytes

	ageMagic      = "age-encryption.org/v1\n"
	sealWork      = 17 // scrypt 2^17: 128 MB and well under a second; the 18 of the age command needs 256 MB, a lot for a NAS
	maxUnsealWork = 18 // so a backup that was locked with that command opens too
)

var (
	errNeedPassword  = errors.New("This backup has a password. Enter it below")
	errWrongPassword = errors.New("That is not the password of this backup")
	errDamaged       = errors.New("This backup is damaged or incomplete")
)

var sealMu sync.Mutex // one at a time, because of the memory it takes

// seal encrypts what is written to the result. Without Close the file is incomplete, and unseal says so.
func seal(w io.Writer, password string) (io.WriteCloser, error) {
	sealMu.Lock()
	defer sealMu.Unlock()
	to, err := age.NewScryptRecipient(password)
	if err != nil {
		return nil, err
	}
	to.SetWorkFactor(sealWork)
	return age.Encrypt(w, to)
}

// unseal opens an uploaded backup: as it is, or decrypted when it has a password. Reading fails with errDamaged when even
// one byte was changed or is missing.
func unseal(r io.Reader, password string) (io.Reader, error) {
	br := bufio.NewReader(r)
	if head, _ := br.Peek(len(ageMagic)); string(head) != ageMagic {
		return br, nil
	}
	if password == "" {
		return nil, errNeedPassword
	}
	id, err := age.NewScryptIdentity(password)
	if err != nil {
		return nil, err
	}
	id.SetMaxWorkFactor(maxUnsealWork)
	sealMu.Lock()
	defer sealMu.Unlock()
	plain, err := age.Decrypt(br, id)
	var no *age.NoIdentityMatchError
	switch {
	case errors.As(err, &no) && strings.Join(no.StanzaTypes, " ") == "scrypt":
		return nil, errWrongPassword
	case err != nil:
		return nil, errDamaged
	}
	return damagedReader{plain}, nil
}

type damagedReader struct{ r io.Reader }

func (d damagedReader) Read(p []byte) (int, error) {
	n, err := d.r.Read(p)
	if err != nil && err != io.EOF {
		err = errDamaged
	}
	return n, err
}
