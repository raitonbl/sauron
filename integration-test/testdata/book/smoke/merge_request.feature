Feature: Merge request pipeline

  Scenario: Deploy waits for a manual trigger
    Given the project "group/x" on service "internal-gitlab"
    When a merge request is opened from "develop" to "main"
    Then a workflow should be triggered
    And within 20m the jobs should be:
      | name      | runs after      | start  | status    |
      | unit-test | lint, sonarqube | AUTO   | SUCCEEDED |
      | deploy    | unit-test       | MANUAL | WAITING   |
    And the log of job "unit-test" should not match "panic:"
    When job "deploy" is triggered
    Then within 10m the status of job "deploy" should be SUCCEEDED
    And the workflow status should be SUCCEEDED
