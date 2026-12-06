// name: TrueAndFalse :many
MATCH (t:true)-[f:false]->(o:Other) RETURN t, f, o
