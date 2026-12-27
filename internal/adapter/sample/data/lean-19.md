{"repo":"cairo-vm-lean","number":19,"title":"step_deterministic without classical choice","author":"bearwallow","state":"merged","base":"main","head":"swarm/bearwallow/step-deterministic","review":"approved","ci":"passed","labels":["proofs:00b7a8"],"hours":52}
The proof went by cases on an undecidable proposition for no reason. The step function is computable, so `rfl` does most of it.

`#print axioms step_deterministic` now lists **propext** and **Quot.sound** only.
