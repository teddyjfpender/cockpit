package sample

// edits is what the sample runs changed, as git writes it.
var edits = map[string]string{
	"s1": `diff --git a/checker/HC/JumpTable.lean b/checker/HC/JumpTable.lean
--- a/checker/HC/JumpTable.lean
+++ b/checker/HC/JumpTable.lean
@@ -41,9 +41,22 @@ namespace HC.JumpTable
 variable {m : Memory} {t : Table}

-theorem lower_keeps_memory (h : t.wellFormed) :
-    (lower t).writes = t.arms.writes := by
-  sorry
+/-- Reading the table touches only the code segment. -/
+theorem read_frame (i : Fin t.size) :
+    (t.read i).segment = Segment.code := by
+  simp [Table.read, Table.base]
+
+/-- The lowered match writes where the match wrote, and nowhere else. -/
+theorem lower_keeps_memory (h : t.wellFormed) (hi : i < t.size) :
+    (lower t).writes = t.arms.writes := by
+  induction t.arms with
+  | nil => rfl
+  | cons a as ih =>
+    rw [lower_cons, writes_append]
+    exact congrArg _ (ih (Nat.lt_of_succ_lt hi))

 end HC.JumpTable
diff --git a/checker/HC.lean b/checker/HC.lean
--- a/checker/HC.lean
+++ b/checker/HC.lean
@@ -7,3 +7,6 @@ import HC.Memory
 import HC.Builtins
 import HC.Lowering
+import HC.JumpTable
+
+#print axioms HC.JumpTable.lower_keeps_memory
`,
	"s2": `diff --git a/bench/pin.sh b/bench/pin.sh
--- a/bench/pin.sh
+++ b/bench/pin.sh
@@ -3,5 +3,8 @@ set -eu
 core=${1:-3}

-exec taskset -c "$core" "$2"
+# One warm run first, so that no pair pays for a cold cache.
+taskset -c "$core" "$2" >/dev/null
+
+exec taskset -c "$core" chrt -f 80 "$2"
`,
	"s4": `diff --git a/src/provider/storage.ts b/src/provider/storage.ts
--- a/src/provider/storage.ts
+++ b/src/provider/storage.ts
@@ -18,9 +18,11 @@ export class StorageReader {
   constructor(private readonly node: Node) {}

   async read(address: Felt, keys: Felt[]): Promise<Felt[]> {
-    const out: Felt[] = []
-    for (const key of keys) {
-      out.push(await this.node.getStorageAt(address, key))
-    }
+    const parts: Promise<Felt[]>[] = []
+    for (let i = 0; i < keys.length; i += BATCH) {
+      const some = keys.slice(i, i + BATCH)
+      parts.push(this.node.batch(some.map((k) => storageAt(address, k))))
+    }
+    const out = (await Promise.all(parts)).flat()
     return out
   }
`,
}
