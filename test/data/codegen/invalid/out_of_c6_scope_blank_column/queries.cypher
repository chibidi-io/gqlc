// name: PeopleAges :many
MATCH (p:Person) RETURN p.age AS _, p.age AS age
