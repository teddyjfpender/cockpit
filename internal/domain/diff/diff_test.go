package diff

import "testing"

const patch = `diff --git a/x.go b/x.go
index 1..2 100644
--- a/x.go
+++ b/x.go
@@ -10,4 +10,5 @@ func f() {
 keep
-	return total + one
+	return total + two
+	extra
 end
\ No newline at end of file
diff --git a/old.txt b/new.txt
similarity index 100%
rename from old.txt
rename to new.txt
diff --git a/logo.png b/logo.png
new file mode 100644
Binary files /dev/null and b/logo.png differ
`

func TestParse(t *testing.T) {
	fs := Parse(patch)
	if len(fs) != 3 {
		t.Fatalf("%d files", len(fs))
	}
	f := fs[0]
	if f.Additions != 2 || f.Deletions != 1 || f.Hunks[0].Section != "func f() {" {
		t.Errorf("%+v", f)
	}
	l := f.Hunks[0].Lines
	if len(l) != 5 || l[0].Old != 10 || l[1].Old != 11 || l[2].New != 11 || l[4].Old != 12 || l[4].New != 13 {
		t.Errorf("line numbers: %+v", l)
	}
	if w := l[2].Words; len(w) != 1 || l[2].Text[w[0].From:w[0].To] != "two" {
		t.Errorf("changed words: %+v", w)
	}
	if fs[1].Status != Renamed || fs[1].OldPath != "old.txt" || fs[2].Status != Added || fs[2].Note == "" {
		t.Errorf("%+v %+v", fs[1], fs[2])
	}
}

func FuzzParse(f *testing.F) {
	f.Add(patch)
	f.Add("diff --git ")
	f.Add("diff --git a/x b/x\n@@ -1 +1 @@\n-a\n+b")
	f.Fuzz(func(t *testing.T, s string) {
		for _, x := range Parse(s) {
			for _, h := range x.Hunks {
				for _, l := range h.Lines {
					for _, w := range l.Words {
						if w.From < 0 || w.To > len(l.Text) || w.From > w.To {
							t.Fatalf("span %v outside %q", w, l.Text)
						}
					}
				}
			}
		}
	})
}
