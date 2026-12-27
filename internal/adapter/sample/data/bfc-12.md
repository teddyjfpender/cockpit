{"repo":"blockifier-c","number":12,"title":"Refuse a missing price by its name","author":"hazeltop","state":"draft","base":"main","head":"swarm/hazeltop/refuse-missing-price","review":"none","ci":"queued","labels":["fees:f3a9bb"],"hours":44}
Rule 3 of the design: **missing is not zero**. A price that nobody gave is now refused when the engine is created, with the name of the field.
