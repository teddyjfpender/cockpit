{"repo":"hairy-cairo","number":128,"title":"Certify match arms with more than 16 variants","author":"montdenier","state":"open","base":"main","head":"swarm/montdenier/certify-match-arms","review":"approved","ci":"passed","labels":["proofs:00b7a8"],"hours":9}
Large enums compile to a jump table, and until now the certificate said nothing about the table. A program with one was **refused**.

This adds a certificate for the table itself:

1. every index the program can compute is inside the table,
2. every entry lands on the arm that Sierra names.

> The checker grows by 60 lines. The compiler grows by 20. That is the right way round: the compiler isn't trusted.

Refused programs in the conformance set: **3 → 0**.
