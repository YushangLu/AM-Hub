// Usage: guestbuild <path-to-wrapper-lite> <linux-amd64-library> <output.cpio.gz>
// Append a deterministic cpio overlay, keeping the original launch program
// and the blank guest disk intact. Rebuilds replace the overlay.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func entry(b *bytes.Buffer, ino int, name string, data []byte, mode int) {
	fmt.Fprint(b, "070701")
	for _, n := range []int{ino, mode, 0, 0, 1, 1, len(data), 0, 0, 0, 0, len(name) + 1, 0} {
		fmt.Fprintf(b, "%08x", n)
	}
	b.WriteString(name)
	b.WriteByte(0)
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
	b.Write(data)
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}
func main() {
	if len(os.Args) != 4 {
		panic("wrapper path, guest executable and output required")
	}
	root := os.Args[1]
	base, e := os.ReadFile(filepath.Join(root, "qemu", "lite-initramfs.cpio.gz"))
	check(e)
	const orig = 50160592
	if len(base) < orig || fmt.Sprintf("%x", sha256.Sum256(base[:orig])) != "d6dbf8f4f432102fb1386ef3b00eabea117bde0970389b469437490dfd090bb2" {
		panic("unexpected guest image")
	}
	script, e := os.ReadFile(filepath.Join(root, "guest-init.sh"))
	check(e)
	if fmt.Sprintf("%x", sha256.Sum256(script)) != "6765fd5d577627dfbc677cda5572a7e622f9521e5b9967944e135113e139296c" {
		panic("unexpected init script")
	}
	// The desktop reads prompts on the VM's inherited serial pipes. Turn
	// off echo before requesting *any* input, including the account name.
	begin := bytes.Index(script, []byte("  $BB stty sane <"))
	end := bytes.Index(script, []byte("  umask 077"))
	if begin < 0 || end <= begin {
		panic("unexpected login script")
	}
	signIn := []byte(`  exec </dev/ttyS0 >/dev/ttyS0 2>&1
  $BB stty sane -echo || finish
  printf 'MDL-ACCOUNT>'
  IFS= read -r account || finish
  [ -n "$account" ] || finish
  printf 'MDL-PASSWORD>'
  IFS= read -r secret || finish
  [ -n "$secret" ] || finish
`)
	script = bytes.Join([][]byte{script[:begin], signIn, script[end:]}, nil)
	script = bytes.Replace(script, []byte("    read -r nothing"), []byte("    echo FAILURE >/dev/ttyS1"), 1)
	boot := []byte("echo \"[MusicDL] Starting local service\"")
	if !bytes.Contains(script, boot) {
		panic("missing boot command")
	}
	// Start only in service mode after mounting the guest data partition.
	script = bytes.Replace(script, boot, []byte("SSL_CERT_FILE=/system/etc/security/cacert.pem GOMEMLIMIT=64MiB GOMAXPROCS=2 /library >/dev/null 2>&1 &"), 1)
	binary, e := os.ReadFile(os.Args[2])
	check(e)
	if !bytes.HasPrefix(binary, []byte("\x7fELF")) {
		panic("expected a Linux binary")
	}
	var overlay bytes.Buffer
	entry(&overlay, 7001, "musicdl-account", script, 0100755)
	entry(&overlay, 7002, "library", binary, 0100755)
	entry(&overlay, 7003, "TRAILER!!!", nil, 0)
	for overlay.Len()%512 != 0 {
		overlay.WriteByte(0)
	}
	var b bytes.Buffer
	b.Write(base[:orig])
	gz := gzip.NewWriter(&b)
	_, e = gz.Write(overlay.Bytes())
	check(e)
	check(gz.Close())
	check(os.WriteFile(os.Args[3], b.Bytes(), 0644))
	fmt.Printf("Account guest ready (%d bytes)\n", b.Len())
}
