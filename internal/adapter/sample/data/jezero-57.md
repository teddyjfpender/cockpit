{"repo":"jezero","number":57,"title":"Check storage proofs without copying them","author":"sapphire","state":"open","base":"main","head":"swarm/sapphire/proofs-no-copy","review":"none","ci":"passed","labels":["speed:ffb000","ts:0098d4"],"hours":30}
The TypeScript binding copied each proof into WebAssembly memory twice. Now it writes it there once, and the verifier reads it in place.

`verifyStorage` goes from 4.4 ms to **3.1 ms** for a 12-level proof.
