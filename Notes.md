# Examples

## Example 1: Type Composition (Single Island)

The code:

```ts
type T = { value: number };
type E = { valueT: T };
```

The output should be:

```json
{
  "numGroups": 1,
  "cohesion": 1,
  "normalizedCohesion": 1,
  "trivial": false,
  "groups": [
    {
      "groupId": 1,
      "members": [
        { "decl": "type T", "line": 1, "col": 6 },
        { "decl": "type E", "line": 2, "col": 6 }
      ]
    }
  ]
}
```

## Example 2: Completely Disconnected Domains (Low Cohesion)

The code:

```ts
interface User {
  name: string;
}
function printUser(u: User) {
  console.log(u.name);
}

const MAX_RETRIES = 3;
function getRetries() {
  return MAX_RETRIES;
}
```

Output:

```json
{
  "numGroups": 2,
  "cohesion": 0.5,
  "normalizedCohesion": 0.3333333333333333,
  "trivial": false,
  "groups": [
    {
      "groupId": 1,
      "members": [
        { "decl": "interface User", "line": 2, "col": 11 },
        { "decl": "function printUser", "line": 3, "col": 10 }
      ]
    },
    {
      "groupId": 2,
      "members": [
        { "decl": "const MAX_RETRIES", "line": 6, "col": 7 },
        { "decl": "function getRetries", "line": 7, "col": 10 }
      ]
    }
  ]
}
```

## Example 3: Function Calls and Return Types

Code:

```ts
type SessionID = string;

function generateSession(): SessionID {
  return "xyz-123";
}

function login() {
  const id = generateSession();
}
```

Output:

```json
{
  "numGroups": 1,
  "cohesion": 1.0,
  "normalizedCohesion": 1.0,
  "trivial": false,
  "groups": [
    {
      "groupId": 1,
      "members": [
        { "decl": "type SessionID", "line": 1, "col": 6 },
        { "decl": "function generateSession", "line": 3, "col": 10 },
        { "decl": "function login", "line": 7, "col": 10 }
      ]
    }
  ]
}
```
