interface User {
  name: string;
}

function printUser(user: User) {
  console.log(user.name);
}

const MAX_RETRIES = 3;

function getRetries() {
  return MAX_RETRIES;
}

function shouldRetry(attempt: number) {
  return attempt < getRetries();
}
